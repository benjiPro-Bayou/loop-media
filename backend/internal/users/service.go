// Package users owns user profiles. Other modules use Service, never the
// users schema.
package users

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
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
	// Bio and Link are the profile extras (ADR 0041); Link is "" when unset.
	Bio  string
	Link string
	// Photo names the profile photo (PhotoKey); nil shows initials.
	Photo *uuid.UUID
}

// ProfileUpdate changes the caller's own profile. Nil fields stay as
// they are; an empty Link removes it.
type ProfileUpdate struct {
	DisplayName *string
	Bio         *string
	Link        *string
	// Handle is the username (ADR 0064).
	Handle *string
}

// Profile limits.
const (
	MaxDisplayNameRunes = 30
	MaxBioRunes         = 80
	MaxLinkRunes        = 200
)

func toUser(u store.UsersUser) User {
	out := User{ID: u.ID, Handle: u.Handle, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt, Bio: u.Bio}
	if u.Link != nil {
		out.Link = *u.Link
	}
	if u.Photo.Valid {
		out.Photo = &u.Photo.UUID
	}
	return out
}

// Service is the users module's public interface.
type Service interface {
	// Me returns the caller's profile, creating it on first use.
	Me(ctx context.Context) (User, error)
	// Get returns any user's public profile. A closed account (ADR 0066) is
	// there only for its owner and moderators.
	Get(ctx context.Context, id uuid.UUID) (User, error)
	// GetMany returns the profiles that exist, in the order given.
	GetMany(ctx context.Context, ids []uuid.UUID) ([]User, error)
	// Search is the staff directory, newest first: q matches an ID exactly
	// or a handle or display name in part. Moderators only (ADR 0022).
	Search(ctx context.Context, q string, after *httpx.Cursor, limit int) (httpx.Page[User], error)
	// Update changes the caller's username, display name, bio and link. Text passes
	// the caption filter (ADR 0024).
	Update(ctx context.Context, in ProfileUpdate) (User, error)
	PhotoService
	SettingsService
}

// Option configures the service: WithFilter screens profile text,
// WithPhotos stores profile photos.
type Option func(*service)

// WithFilter screens display names and bios with the moderation rules
// (ADR 0024); without it nothing is screened.
func WithFilter(f rules.Filter) Option { return func(s *service) { s.filter = f } }

// New returns the PostgreSQL-backed service.
func New(pool *pgxpool.Pool, opts ...Option) Service {
	s := &service{pool: pool, q: store.New(pool), filter: rules.None{}}
	for _, o := range opts {
		o(s)
	}
	return s
}

type service struct {
	pool   *pgxpool.Pool
	q      *store.Queries
	filter rules.Filter
	photos PhotoStore
}

func (s *service) Update(ctx context.Context, in ProfileUpdate) (User, error) {
	if _, err := s.Me(ctx); err != nil { // the profile exists from here on
		return User{}, err
	}
	p, err := authz.FromContext(ctx)
	if err != nil {
		return User{}, err
	}
	arg := store.UpdateProfileParams{ID: p.UserID}
	var text []string
	handle := ""
	if in.Handle != nil {
		if handle, err = cleanHandle(*in.Handle); err != nil {
			return User{}, err
		}
		text = append(text, handle)
	}
	if in.DisplayName != nil {
		n := strings.TrimSpace(*in.DisplayName)
		if n == "" || utf8.RuneCountInString(n) > MaxDisplayNameRunes {
			return User{}, httpx.Validation("", httpx.FieldError{Field: "display_name", Message: "must be 1 to 30 characters"})
		}
		arg.DisplayName, text = &n, append(text, n)
	}
	if in.Bio != nil {
		b := strings.TrimSpace(*in.Bio)
		if utf8.RuneCountInString(b) > MaxBioRunes {
			return User{}, httpx.Validation("", httpx.FieldError{Field: "bio", Message: "must be at most 80 characters"})
		}
		arg.Bio = &b
		if b != "" {
			text = append(text, b)
		}
	}
	if in.Link != nil {
		l := strings.TrimSpace(*in.Link)
		if l == "" {
			arg.ClearLink = true
		} else {
			if !strings.Contains(l, "://") {
				l = "https://" + l
			}
			u, err := url.Parse(l)
			if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || utf8.RuneCountInString(l) > MaxLinkRunes {
				return User{}, httpx.Validation("", httpx.FieldError{Field: "link", Message: "must be an https link of at most 200 characters"})
			}
			arg.Link, text = &l, append(text, l)
		}
	}
	for _, t := range text {
		// Block rules refuse the change (422); a link to a blocked domain
		// is caught here too.
		if _, err := s.filter.Screen(ctx, rules.SurfaceCaption, p.UserID, t); err != nil {
			return User{}, err
		}
	}
	var u store.UsersUser
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		renamed := false
		if handle != "" {
			if renamed, err = rename(ctx, q, p.UserID, handle, time.Now().UTC()); err != nil {
				return err
			}
		}
		if u, err = q.UpdateProfile(ctx, arg); err != nil {
			return err
		}
		if !renamed && in.DisplayName == nil {
			return nil
		}
		// Search finds people by both names.
		_, err := events.Write(ctx, tx, createdEvent(u))
		return err
	})
	if err != nil {
		return User{}, err
	}
	return toUser(u), nil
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
	return toUser(u), nil
}

func (s *service) Get(ctx context.Context, id uuid.UUID) (User, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return User{}, err
	}
	u, err := s.q.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, httpx.NotFound("")
	}
	if err != nil {
		return User{}, err
	}
	closed, err := s.closedTo(ctx, p, []uuid.UUID{id})
	if err != nil {
		return User{}, err
	}
	if closed[id] {
		return User{}, httpx.NotFound("")
	}
	return toUser(u), nil
}

func (s *service) GetMany(ctx context.Context, ids []uuid.UUID) ([]User, error) {
	p, err := authz.FromContext(ctx)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	closed, err := s.closedTo(ctx, p, ids)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.UsersByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]store.UsersUser, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	out := make([]User, 0, len(rows))
	for _, id := range ids {
		if u, ok := byID[id]; ok && !closed[id] {
			out = append(out, toUser(u))
		}
	}
	return out, nil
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
		us[i] = toUser(u)
	}
	return httpx.BuildPage(us, limit, func(u User) httpx.Cursor { return httpx.Cursor{At: u.CreatedAt, ID: u.ID} }), nil
}

// CreatedAt returns when a user's profile was created (their first sign-in),
// or pgx.ErrNoRows. It has no authorization check: it is for background
// consumers such as the media pipeline's new-account hold, never for a
// request handler.
// Handle returns a user's handle, for titles other modules show (the
// media handler's original sounds, ADR 0041). No caller check.
func Handle(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) (string, error) {
	u, err := store.New(pool).GetUser(ctx, id)
	if err != nil {
		return "", err
	}
	return u.Handle, nil
}

func CreatedAt(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID) (time.Time, error) {
	u, err := store.New(pool).GetUser(ctx, id)
	if err != nil {
		return time.Time{}, err
	}
	return u.CreatedAt, nil
}
