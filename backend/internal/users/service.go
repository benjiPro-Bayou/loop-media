// Package users owns user profiles. Other modules use Service, never the
// users schema.
package users

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/users/store"
)

// User is a profile.
type User struct {
	ID          uuid.UUID
	Handle      string
	DisplayName string
	CreatedAt   time.Time
}

// Service is the users module's public interface.
type Service interface {
	// Me returns the caller's profile, creating it on first use.
	Me(ctx context.Context) (User, error)
	// Get returns any user's public profile.
	Get(ctx context.Context, id uuid.UUID) (User, error)
	// Search is the staff directory, newest first: q matches an ID exactly
	// or a handle or display name in part. Moderators only (ADR 0022).
	Search(ctx context.Context, q string, after *httpx.Cursor, limit int) (httpx.Page[User], error)
}

// New returns the PostgreSQL-backed service.
func New(pool *pgxpool.Pool) Service { return &service{pool: pool, q: store.New(pool)} }

type service struct {
	pool *pgxpool.Pool
	q    *store.Queries
}

var handleClean = regexp.MustCompile(`[^a-z0-9._]`)

func (s *service) Me(ctx context.Context) (User, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return User{}, err
	}
	handle := handleClean.ReplaceAllString(strings.ToLower(p.Username), "")
	if len(handle) < 3 {
		handle = "user" + strings.ReplaceAll(p.UserID.String(), "-", "")[:8]
	}
	if len(handle) > 30 {
		handle = handle[:30]
	}
	taken, err := s.q.HandleTaken(ctx, store.HandleTakenParams{Handle: handle, ID: p.UserID})
	if err != nil {
		return User{}, err
	}
	if taken {
		handle = handle + strings.ReplaceAll(p.UserID.String(), "-", "")[:6]
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = handle
	}
	var u store.UsersUser
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		rows, err := q.InsertUser(ctx, store.InsertUserParams{ID: p.UserID, Handle: handle, DisplayName: name})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			u, err = q.GetUser(ctx, p.UserID)
			return err
		}
		u = rows[0]
		_, err = events.Write(ctx, tx, createdEvent(u))
		return err
	})
	if err != nil {
		return User{}, err
	}
	return User{ID: u.ID, Handle: u.Handle, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt}, nil
}

func (s *service) Get(ctx context.Context, id uuid.UUID) (User, error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return User{}, err
	}
	u, err := s.q.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, httpx.NotFound("")
	}
	if err != nil {
		return User{}, err
	}
	return User{ID: u.ID, Handle: u.Handle, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt}, nil
}

// createdEvent carries public profile fields only, for search and other
// consumers.
func createdEvent(u store.UsersUser) events.Event {
	return events.Event{Subject: events.SubjectUserCreated, Payload: map[string]any{
		"user_id": u.ID, "handle": u.Handle, "display_name": u.DisplayName, "created_at": u.CreatedAt.UTC(),
	}}
}

// ReplayCreated writes user.created again for every profile, in batches,
// so a new or rebuilt search index catches up. Consumers are idempotent.
// It returns how many events it wrote.
func ReplayCreated(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	n, after := 0, uuid.Nil
	for {
		var rows []store.UsersUser
		err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
			var err error
			if rows, err = store.New(tx).ListUsersAfter(ctx, store.ListUsersAfterParams{After: after, Lim: 500}); err != nil {
				return err
			}
			for _, u := range rows {
				if _, err := events.Write(ctx, tx, createdEvent(u)); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil || len(rows) == 0 {
			return n, err
		}
		n += len(rows)
		after = rows[len(rows)-1].ID
	}
}

func (s *service) Search(ctx context.Context, q string, after *httpx.Cursor, limit int) (httpx.Page[User], error) {
	if _, err := authz.RequireRole(ctx, authz.RoleModerator); err != nil {
		return httpx.Page[User]{}, err
	}
	q = strings.TrimSpace(q)
	if utf8.RuneCountInString(q) > 100 {
		return httpx.Page[User]{}, httpx.Validation("", httpx.FieldError{Field: "q", Message: "must be at most 100 characters"})
	}
	// LIKE wildcards in q are matched literally.
	q = strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q)
	arg := store.SearchUsersParams{Q: q, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.SearchUsers(ctx, arg)
	if err != nil {
		return httpx.Page[User]{}, err
	}
	us := make([]User, len(rows))
	for i, u := range rows {
		us[i] = User{ID: u.ID, Handle: u.Handle, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt}
	}
	return httpx.BuildPage(us, limit, func(u User) httpx.Cursor { return httpx.Cursor{At: u.CreatedAt, ID: u.ID} }), nil
}

// CreatedAt returns when a user's profile was created (their first sign-in),
// or pgx.ErrNoRows. It has no authorization check: it is for background
// consumers such as the media pipeline's new-account hold, never for a
// request handler.
func CreatedAt(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) (time.Time, error) {
	u, err := store.New(pool).GetUser(ctx, id)
	if err != nil {
		return time.Time{}, err
	}
	return u.CreatedAt, nil
}
