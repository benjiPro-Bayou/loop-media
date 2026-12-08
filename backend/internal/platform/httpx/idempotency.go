package httpx

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IdempotencyKeyHeader is the request header clients send on create and
// money-moving operations.
const IdempotencyKeyHeader = "Idempotency-Key"

// IdempotencyTTL is how long a stored result is replayed.
const IdempotencyTTL = 24 * time.Hour

// ErrIdempotencyInProgress means another request with the same key has
// not finished yet.
var ErrIdempotencyInProgress = errors.New("idempotency: request in progress")

// StoredResponse is a response saved for replay.
type StoredResponse struct {
	Status      int
	ContentType string
	Body        []byte
}

// IdempotencyStore persists keys and their results.
type IdempotencyStore interface {
	// Begin claims key for requestHash. It returns a stored response when
	// the key already completed with the same hash, a 422 problem when the
	// hash differs, and ErrIdempotencyInProgress while another request
	// holds the key.
	Begin(ctx context.Context, scope, key, requestHash string) (*StoredResponse, error)
	Complete(ctx context.Context, scope, key string, resp StoredResponse) error
	// Release forgets a claim so the client can retry (used after 5xx).
	Release(ctx context.Context, scope, key string) error
}

// IdempotencyMiddleware replays results for repeated Idempotency-Key
// requests. scope returns the caller identity, so keys never collide
// across users. Presence of the header on operations that require it is
// enforced by OpenAPI request validation, which runs before this.
func IdempotencyMiddleware(store IdempotencyStore, scope func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get(IdempotencyKeyHeader)
			if key == "" || r.Method != http.MethodPost {
				next.ServeHTTP(w, r)
				return
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				WriteProblem(w, r, RequestTooLarge(""))
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))

			sc := scope(r)
			hash := requestHash(r.Method, r.URL.Path, body)
			stored, err := store.Begin(r.Context(), sc, key, hash)
			switch {
			case errors.Is(err, ErrIdempotencyInProgress):
				WriteProblem(w, r, Conflict("a request with this Idempotency-Key is still in progress"))
				return
			case err != nil:
				WriteProblem(w, r, err)
				return
			case stored != nil:
				w.Header().Set("Content-Type", stored.ContentType)
				w.Header().Set("Idempotent-Replayed", "true")
				w.WriteHeader(stored.Status)
				// Replays this API's own stored JSON response with its stored
				// Content-Type; nosniff is set on every response.
				_, _ = w.Write(stored.Body) // #nosec G705 -- our own stored JSON, not user-controlled markup
				return
			}

			rec := &recorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)
			// Detach from the request context: the result must be saved
			// even if the client has gone away.
			ctx := context.WithoutCancel(r.Context())
			if rec.status >= 500 {
				_ = store.Release(ctx, sc, key)
				return
			}
			_ = store.Complete(ctx, sc, key, StoredResponse{
				Status: rec.status, ContentType: rec.Header().Get("Content-Type"), Body: rec.buf.Bytes(),
			})
		})
	}
}

func requestHash(method, path string, body []byte) string {
	h := sha256.New()
	h.Write([]byte(method))
	h.Write([]byte{0})
	h.Write([]byte(path))
	h.Write([]byte{0})
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

type recorder struct {
	http.ResponseWriter
	status int
	buf    bytes.Buffer
}

func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	r.buf.Write(b)
	return r.ResponseWriter.Write(b)
}

// PGIdempotencyStore keeps keys in platform.idempotency_keys.
type PGIdempotencyStore struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

func (s *PGIdempotencyStore) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Begin implements IdempotencyStore.
func (s *PGIdempotencyStore) Begin(ctx context.Context, scope, key, hash string) (*StoredResponse, error) {
	now := s.now()
	// Expired claims are removed first so the key can be reused.
	if _, err := s.Pool.Exec(ctx,
		`DELETE FROM platform.idempotency_keys WHERE scope = $1 AND key = $2 AND created_at < $3`,
		scope, key, now.Add(-IdempotencyTTL)); err != nil {
		return nil, err
	}
	tag, err := s.Pool.Exec(ctx,
		`INSERT INTO platform.idempotency_keys (scope, key, request_hash, created_at)
		 VALUES ($1, $2, $3, $4) ON CONFLICT (scope, key) DO NOTHING`,
		scope, key, hash, now)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 1 {
		return nil, nil
	}
	var (
		storedHash  string
		status      *int32
		contentType *string
		body        []byte
	)
	err = s.Pool.QueryRow(ctx,
		`SELECT request_hash, response_status, response_content_type, response_body
		 FROM platform.idempotency_keys WHERE scope = $1 AND key = $2`,
		scope, key).Scan(&storedHash, &status, &contentType, &body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrIdempotencyInProgress
	}
	if err != nil {
		return nil, err
	}
	if storedHash != hash {
		return nil, Unprocessable("idempotency-key-reused", "Idempotency-Key reused with a different request",
			"send a new Idempotency-Key for a different request")
	}
	if status == nil {
		return nil, ErrIdempotencyInProgress
	}
	ct := "application/json"
	if contentType != nil {
		ct = *contentType
	}
	return &StoredResponse{Status: int(*status), ContentType: ct, Body: body}, nil
}

// Complete implements IdempotencyStore.
func (s *PGIdempotencyStore) Complete(ctx context.Context, scope, key string, resp StoredResponse) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE platform.idempotency_keys
		 SET response_status = $3, response_content_type = $4, response_body = $5
		 WHERE scope = $1 AND key = $2`,
		scope, key, resp.Status, resp.ContentType, resp.Body)
	return err
}

// Release implements IdempotencyStore.
func (s *PGIdempotencyStore) Release(ctx context.Context, scope, key string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM platform.idempotency_keys WHERE scope = $1 AND key = $2`, scope, key)
	return err
}
