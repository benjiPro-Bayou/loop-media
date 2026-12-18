package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/identity/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Phone sign-up (ADR 0052): a 6-digit code by SMS proves the number, then
// core-api creates the Keycloak account with the number as its username,
// so the person signs in with their number and password like anyone else.
// The endpoints are outside /v1 because the caller has no token yet.
const (
	PhoneStartPath  = "/signup/phone/start"
	PhoneVerifyPath = "/signup/phone/verify"

	PhoneCodeTTL      = 10 * time.Minute
	PhoneResendAfter  = 30 * time.Second
	PhoneSendsPerHour = 5
	PhoneMaxAttempts  = 5
	MinPasswordLength = 8
)

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// PhoneAccounts creates phone accounts in the directory.
type PhoneAccounts interface {
	// CreatePhoneUser creates an enabled account; the username is the
	// number. A taken username is a 409 problem.
	CreatePhoneUser(ctx context.Context, phone, password, firstName, lastName string) (uuid.UUID, error)
}

// PhoneSignupConfig configures phone sign-up.
type PhoneSignupConfig struct {
	SMS      SMSSender
	Accounts PhoneAccounts
	// Prefixes are the country codes codes may be sent to (default +251):
	// SMS to other countries costs more and invites toll fraud.
	Prefixes []string
	// IPLimiter, when set, limits requests per client address.
	IPLimiter httpx.RateLimiter
	// FixedCode, when set, is sent instead of a random code. Only for the
	// fake SMS sender in development and testing builds.
	FixedCode string
}

// PhoneSignup serves the phone sign-up endpoints.
type PhoneSignup struct {
	cfg  PhoneSignupConfig
	pool *pgxpool.Pool
	q    *store.Queries
	now  func() time.Time
}

// NewPhoneSignup returns the phone sign-up service.
func NewPhoneSignup(pool *pgxpool.Pool, cfg PhoneSignupConfig) *PhoneSignup {
	if len(cfg.Prefixes) == 0 {
		cfg.Prefixes = []string{"+251"}
	}
	return &PhoneSignup{cfg: cfg, pool: pool, q: store.New(pool), now: time.Now}
}

func (s *PhoneSignup) allowed(phone string) bool {
	if !e164.MatchString(phone) {
		return false
	}
	for _, p := range s.cfg.Prefixes {
		if strings.HasPrefix(phone, p) {
			return true
		}
	}
	return false
}

func codeHash(salt []byte, phone, code string) []byte {
	h := sha256.New()
	h.Write(salt)
	h.Write([]byte(phone + "|" + code))
	return h.Sum(nil)
}

// Start sends a new code to phone.
func (s *PhoneSignup) Start(ctx context.Context, phone string) error {
	if !s.allowed(phone) {
		return httpx.Validation("", httpx.FieldError{Field: "phone", Message: "must be a supported mobile number in international format, such as +251911234567"})
	}
	code := s.cfg.FixedCode
	if code == "" {
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			return err
		}
		code = fmt.Sprintf("%06d", n.Int64())
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	now := s.now()
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		sends, window := int32(1), now
		row, err := q.GetPhoneCodeForUpdate(ctx, phone)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		default:
			if now.Sub(row.SentAt) < PhoneResendAfter {
				return tooMany("wait a moment before asking for another code")
			}
			if now.Sub(row.WindowStart) < time.Hour {
				if row.Sends >= PhoneSendsPerHour {
					return tooMany("too many codes for this number; try again later")
				}
				sends, window = row.Sends+1, row.WindowStart
			}
		}
		return q.UpsertPhoneCode(ctx, store.UpsertPhoneCodeParams{Phone: phone, Salt: salt, CodeHash: codeHash(salt, phone, code),
			Sends: sends, WindowStart: window, SentAt: now, ExpiresAt: now.Add(PhoneCodeTTL)})
	})
	if err != nil {
		return err
	}
	if err := s.cfg.SMS.Send(ctx, phone, "Your Loop code is "+code+". It expires in 10 minutes. Never share it."); err != nil {
		slog.ErrorContext(ctx, "phone signup: sms failed", "err", err)
		return httpx.Unavailable("sms-unavailable", "Could not send the code", "the text message service did not answer; try again")
	}
	return nil
}

// PhoneAccount is what Verify needs to create the account.
type PhoneAccount struct {
	Phone, Code, Password, FirstName, LastName string
}

// Verify checks the code and creates the account.
func (s *PhoneSignup) Verify(ctx context.Context, a PhoneAccount) (uuid.UUID, error) {
	var fields []httpx.FieldError
	if !s.allowed(a.Phone) {
		fields = append(fields, httpx.FieldError{Field: "phone", Message: "must be a supported mobile number"})
	}
	if len(a.Code) != 6 || strings.Trim(a.Code, "0123456789") != "" {
		fields = append(fields, httpx.FieldError{Field: "code", Message: "must be the 6-digit code"})
	}
	if utf8.RuneCountInString(a.Password) < MinPasswordLength || len(a.Password) > 128 {
		fields = append(fields, httpx.FieldError{Field: "password", Message: fmt.Sprintf("must be %d to 128 characters", MinPasswordLength)})
	}
	for _, f := range []struct{ name, v string }{{"first_name", a.FirstName}, {"last_name", a.LastName}} {
		if n := utf8.RuneCountInString(strings.TrimSpace(f.v)); n < 1 || n > 100 {
			fields = append(fields, httpx.FieldError{Field: f.name, Message: "must be 1 to 100 characters"})
		}
	}
	if len(fields) > 0 {
		return uuid.Nil, httpx.Validation("", fields...)
	}
	wrong := httpx.Unprocessable("phone-code-wrong", "Wrong or expired code", "check the code in the text message, or ask for a new one")
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		row, err := q.GetPhoneCodeForUpdate(ctx, a.Phone)
		if errors.Is(err, pgx.ErrNoRows) {
			return wrong
		} else if err != nil {
			return err
		}
		if s.now().After(row.ExpiresAt) || row.Attempts >= PhoneMaxAttempts {
			return wrong
		}
		if subtle.ConstantTimeCompare(codeHash(row.Salt, a.Phone, a.Code), row.CodeHash) != 1 {
			return errWrongCode
		}
		return nil
	})
	if errors.Is(err, errWrongCode) {
		// Counted outside the rolled-back transaction.
		if err := s.q.AddPhoneCodeAttempt(ctx, a.Phone); err != nil {
			return uuid.Nil, err
		}
		return uuid.Nil, wrong
	}
	if err != nil {
		return uuid.Nil, err
	}
	// The code is used up only once the account exists, so a directory
	// outage does not cost the person a code.
	id, err := s.cfg.Accounts.CreatePhoneUser(ctx, a.Phone, a.Password, strings.TrimSpace(a.FirstName), strings.TrimSpace(a.LastName))
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.q.DeletePhoneCode(ctx, a.Phone); err != nil {
		slog.WarnContext(ctx, "phone signup: code not deleted", "err", err)
	}
	return id, nil
}

func tooMany(detail string) *httpx.Problem {
	return &httpx.Problem{Type: httpx.ProblemTypeBase + "rate-limited", Title: "Too many requests", Status: http.StatusTooManyRequests, Detail: detail}
}

var errWrongCode = errors.New("identity: wrong code")

// Purge deletes codes that expired and whose send window closed.
func (s *PhoneSignup) Purge(ctx context.Context, now time.Time) (int64, error) {
	return s.q.PurgePhoneCodes(ctx, now.Add(-time.Hour))
}

// clientIP is the address the ingress saw: the last X-Forwarded-For entry
// (NGINX appends it; core-api takes traffic only from the ingress), else
// the peer address.
func clientIP(r *http.Request) string {
	if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
		parts := strings.Split(xff[len(xff)-1], ",")
		if ip := strings.TrimSpace(parts[len(parts)-1]); net.ParseIP(ip) != nil {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Handler serves PhoneStartPath and PhoneVerifyPath.
func (s *PhoneSignup) Handler() http.Handler {
	mux := http.NewServeMux()
	limited := func(h func(w http.ResponseWriter, r *http.Request) error) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if s.cfg.IPLimiter != nil {
				d, err := s.cfg.IPLimiter.Allow(r.Context(), "signup-ip:"+clientIP(r))
				if err == nil && !d.Allowed {
					w.Header().Set("Retry-After", strconv.Itoa(int(d.Reset/time.Second)+1))
					httpx.WriteProblem(w, r, tooMany("too many sign-up attempts from this network; try again later"))
					return
				}
			}
			if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
				httpx.WriteProblem(w, r, &httpx.Problem{Type: "about:blank", Title: "Unsupported Media Type", Status: http.StatusUnsupportedMediaType})
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
			if err := h(w, r); err != nil {
				httpx.WriteProblem(w, r, err)
			}
		}
	}
	mux.HandleFunc("POST "+PhoneStartPath, limited(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			Phone string `json:"phone"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return httpx.Validation("body must be JSON with a phone")
		}
		if err := s.Start(r.Context(), in.Phone); err != nil {
			return err
		}
		w.WriteHeader(http.StatusAccepted)
		return nil
	}))
	mux.HandleFunc("POST "+PhoneVerifyPath, limited(func(w http.ResponseWriter, r *http.Request) error {
		var in struct {
			Phone     string `json:"phone"`
			Code      string `json:"code"`
			Password  string `json:"password"`
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return httpx.Validation("body must be JSON")
		}
		id, err := s.Verify(r.Context(), PhoneAccount{Phone: in.Phone, Code: in.Code, Password: in.Password, FirstName: in.FirstName, LastName: in.LastName})
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		return json.NewEncoder(w).Encode(map[string]string{"id": id.String(), "username": in.Phone})
	}))
	return mux
}
