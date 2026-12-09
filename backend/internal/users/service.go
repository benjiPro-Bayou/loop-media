// Package users owns user profiles. Other modules use Service, never the
// users schema.
package users

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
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
}

// New returns the PostgreSQL-backed service.
func New(pool *pgxpool.Pool) Service { return &service{q: store.New(pool)} }

type service struct{ q *store.Queries }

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
	u, err := s.q.UpsertUser(ctx, store.UpsertUserParams{ID: p.UserID, Handle: handle, DisplayName: name})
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
