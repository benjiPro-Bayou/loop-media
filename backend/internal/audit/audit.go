// Package audit records privileged actions in the append-only, hash-chained
// audit.events table and verifies the chain.
//
// Record writes inside the caller's transaction, so an audit row commits or
// rolls back with the business write it describes. The database assigns the
// sequence number, timestamp and hashes (see the audit migration); this
// package re-implements the hash so Verify does not trust the database's
// own function.
package audit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Actions recorded by core-api.
const (
	ActionPayoutRequested         = "payout.requested"
	ActionPayoutApproved          = "payout.approved"
	ActionConnectorCreated        = "connector.created"
	ActionConnectorVersionCreated = "connector.version_created"
)

// Entry is one audited action. Details must not carry secrets or full PII:
// store IDs and the fields an auditor needs.
type Entry struct {
	ActorID     uuid.UUID // uuid.Nil for system actions
	Action      string
	SubjectType string
	SubjectID   uuid.UUID
	Details     map[string]any
}

// Record appends e to the audit log inside tx.
func Record(ctx context.Context, tx pgx.Tx, e Entry) error {
	details := e.Details
	if details == nil {
		details = map[string]any{}
	}
	body, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("audit: details: %w", err)
	}
	actor := uuid.NullUUID{UUID: e.ActorID, Valid: e.ActorID != uuid.Nil}
	_, err = tx.Exec(ctx,
		`INSERT INTO audit.events (id, actor_id, action, subject_type, subject_id, details)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		uuid.New(), actor, e.Action, e.SubjectType, e.SubjectID, body)
	if err != nil {
		return fmt.Errorf("audit: record %s: %w", e.Action, err)
	}
	return nil
}

// Querier runs read queries; *pgxpool.Pool and pgx.Tx satisfy it.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// Report is the result of Verify. Intact is false when BrokenAt names the
// first row whose sequence, link or hash does not match.
type Report struct {
	Rows     int64
	Head     []byte // hash of the last row; publish it to anchor the chain
	Intact   bool
	BrokenAt int64
	Reason   string

	lastSeq int64
}

// Row holds the hashed fields of one audit row, rendered as the migration's
// audit.canonical() renders them.
type Row struct {
	Seq         int64
	ID          string
	OccurredAt  string
	ActorID     string
	Action      string
	SubjectType string
	SubjectID   string
	Details     string
	PrevHash    []byte
	Hash        []byte
}

var genesis = make([]byte, sha256.Size)

// Canonical is the length-prefixed encoding that is hashed.
func (r Row) Canonical() string {
	fields := []string{strconv.FormatInt(r.Seq, 10), r.ID, r.OccurredAt, r.ActorID,
		r.Action, r.SubjectType, r.SubjectID, r.Details}
	var b strings.Builder
	for i, f := range fields {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(strconv.Itoa(len(f)))
		b.WriteByte(':')
		b.WriteString(f)
	}
	return b.String()
}

// ComputeHash returns sha256(prev || canonical(r)).
func ComputeHash(prev []byte, r Row) []byte {
	h := sha256.New()
	h.Write(prev)
	h.Write([]byte(r.Canonical()))
	return h.Sum(nil)
}

// verifyBatch bounds each query so a long chain stays within the
// connection's statement timeout.
const verifyBatch = 5000

// Verify walks the whole chain in sequence order.
func Verify(ctx context.Context, q Querier) (Report, error) {
	rep := Report{Intact: true}
	prev := genesis
	for {
		n, err := verifyFrom(ctx, q, &rep, &prev)
		if err != nil {
			return Report{}, err
		}
		if n < verifyBatch {
			break
		}
	}
	rep.Head = prev
	return rep, nil
}

func verifyFrom(ctx context.Context, q Querier, rep *Report, prev *[]byte) (int, error) {
	rows, err := q.Query(ctx, `
		SELECT seq, id::text,
		       to_char(occurred_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
		       coalesce(actor_id::text, ''), action, subject_type, subject_id::text, details::text,
		       prev_hash, hash
		FROM audit.events WHERE seq > $1 ORDER BY seq LIMIT $2`, rep.lastSeq, verifyBatch)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var r Row
		if err := rows.Scan(&r.Seq, &r.ID, &r.OccurredAt, &r.ActorID, &r.Action, &r.SubjectType,
			&r.SubjectID, &r.Details, &r.PrevHash, &r.Hash); err != nil {
			return 0, err
		}
		if reason := check(rep.Rows+1, *prev, r); reason != "" && rep.Intact {
			rep.Intact, rep.BrokenAt, rep.Reason = false, r.Seq, reason
		}
		rep.Rows++
		rep.lastSeq = r.Seq
		*prev = r.Hash
		n++
	}
	return n, rows.Err()
}

func check(wantSeq int64, prev []byte, r Row) string {
	switch {
	case r.Seq != wantSeq:
		return fmt.Sprintf("expected seq %d, found %d (row missing or inserted)", wantSeq, r.Seq)
	case !bytes.Equal(r.PrevHash, prev):
		return "prev_hash does not match the previous row's hash"
	case !bytes.Equal(r.Hash, ComputeHash(prev, r)):
		return "hash does not match the row's contents"
	}
	return ""
}
