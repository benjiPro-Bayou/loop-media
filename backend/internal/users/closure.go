package users

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/users/store"
)

// Closing an account (ADR 0066). Package erasure drives this; other
// modules only ask who is closed.

// Kinds of closure.
const (
	ClosureDeactivated = "deactivated"
	ClosureDeletion    = "deletion"
)

// ErasureGrace is how long someone can change their mind.
const ErasureGrace = 30 * 24 * time.Hour

// Closure is an account its owner closed.
type Closure struct {
	Kind        string
	RequestedAt time.Time
	// EraseAt is set for a deletion.
	EraseAt *time.Time
	Erased  bool
}

func toClosure(r store.UsersClosure) Closure {
	return Closure{Kind: r.Kind, RequestedAt: r.RequestedAt, EraseAt: r.EraseAt, Erased: r.ErasedAt != nil}
}

// Close hides user's account, and for a deletion sets the day it is erased.
// It returns pgx.ErrNoRows when it was erased already.
func Close(ctx context.Context, tx pgx.Tx, user uuid.UUID, kind string, now time.Time) (Closure, error) {
	arg := store.PutClosureParams{UserID: user, Kind: kind}
	if kind == ClosureDeletion {
		at := now.Add(ErasureGrace)
		arg.EraseAt = &at
	}
	r, err := store.New(tx).PutClosure(ctx, arg)
	return toClosure(r), err
}

// Reopen brings a closed account back and says whether it was closed. An
// erased one stays erased.
func Reopen(ctx context.Context, tx pgx.Tx, user uuid.UUID) (bool, error) {
	n, err := store.New(tx).DeleteClosure(ctx, user)
	return n > 0, err
}

// GetClosure returns a user's closure, or nil. No caller check.
func GetClosure(ctx context.Context, pool *pgxpool.Pool, user uuid.UUID) (*Closure, error) {
	r, err := store.New(pool).GetClosure(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c := toClosure(r)
	return &c, nil
}

// ClosedAmong returns those of ids whose account is closed.
func (s *service) ClosedAmong(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return s.q.ClosedAmong(ctx, ids)
}

// closedTo returns those of ids the caller must not see because they are
// closed. People see themselves, and moderators see everyone.
func (s *service) closedTo(ctx context.Context, p authz.Principal, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	if p.HasRole(authz.RoleModerator) {
		return nil, nil
	}
	closed, err := s.ClosedAmong(ctx, ids)
	if err != nil || len(closed) == 0 {
		return nil, err
	}
	out := make(map[uuid.UUID]bool, len(closed))
	for _, id := range closed {
		out[id] = id != p.UserID
	}
	return out, nil
}

// DueForErasure lists accounts whose time to change their mind is over.
func DueForErasure(ctx context.Context, pool *pgxpool.Pool, now time.Time, limit int32) ([]uuid.UUID, error) {
	return store.New(pool).DueClosures(ctx, store.DueClosuresParams{Now: now, RowLimit: limit})
}

// LockForErasure holds the closure until the transaction ends and says
// whether the account is still due.
func LockForErasure(ctx context.Context, tx pgx.Tx, user uuid.UUID, now time.Time) (bool, error) {
	_, err := store.New(tx).LockDueClosure(ctx, store.LockDueClosureParams{UserID: user, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// PostponeErasure sets a later day.
func PostponeErasure(ctx context.Context, tx pgx.Tx, user uuid.UUID, at time.Time) error {
	return store.New(tx).PostponeErasure(ctx, store.PostponeErasureParams{UserID: user, EraseAt: at})
}

// Erase removes the profile: the row stays as "Deleted account", because
// accounts and moderation records point at it. It returns the key of the
// profile photo to delete, or "".
func Erase(ctx context.Context, tx pgx.Tx, user uuid.UUID) (string, error) {
	q := store.New(tx)
	u, err := q.GetUserForUpdate(ctx, user)
	if err != nil {
		return "", err
	}
	for _, del := range []func(context.Context, uuid.UUID) error{
		q.EraseSettings, q.EraseScreenTime, q.EraseFamilyInvites, q.EraseFamilyLinks, q.EraseOldHandles, q.MarkErased,
	} {
		if err := del(ctx, user); err != nil {
			return "", err
		}
	}
	// A dash is not allowed in usernames, so nobody can hold this one.
	if err := q.AnonymizeUser(ctx, store.AnonymizeUserParams{ID: user, Handle: "deleted-" + strings.ReplaceAll(user.String(), "-", "")[:20]}); err != nil {
		return "", err
	}
	if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectUserErased, Payload: map[string]any{"user_id": user}}); err != nil {
		return "", err
	}
	if !u.Photo.Valid {
		return "", nil
	}
	return PhotoKey(user, u.Photo.UUID), nil
}

// Export returns what this module keeps about a user, as a JSON object. The
// caller checks who asks.
func Export(ctx context.Context, pool *pgxpool.Pool, user uuid.UUID) ([]byte, error) {
	return store.New(pool).ExportUser(ctx, user)
}
