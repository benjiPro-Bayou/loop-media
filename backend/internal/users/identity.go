package users

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/images"
	"github.com/benjipro-bayou/loop-media/backend/internal/users/store"
)

// The username and the profile photo (ADR 0064).

// HandleEvery is how long after a username change the next one is allowed,
// and how long the old one stays reserved for its owner.
const HandleEvery = 30 * 24 * time.Hour

// PhotoSide is the stored photo's width and height at most.
const PhotoSide = 512

var handleForm = regexp.MustCompile(`^[a-z0-9_]([a-z0-9._]{1,28})[a-z0-9_]$`)

// reservedHandles look official, so nobody may take them.
var reservedHandles = []string{"loop", "loop.app", "loop.support", "admin", "administrator", "moderator", "official", "security", "support", "help"}

func cleanHandle(h string) (string, error) {
	h = strings.ToLower(strings.TrimSpace(h))
	if !handleForm.MatchString(h) {
		return "", httpx.Validation("", httpx.FieldError{Field: "handle", Message: "must be 3 to 30 letters, numbers, dots or underscores, and not start or end with a dot"})
	}
	if slices.Contains(reservedHandles, h) {
		return "", handleTaken()
	}
	return h, nil
}

func handleTaken() error {
	p := httpx.Conflict("this username is taken")
	p.Type = strings.TrimSuffix(p.Type, "conflict") + "handle-taken"
	return p
}

// rename changes a user's handle and says whether it was different.
func rename(ctx context.Context, q *store.Queries, id uuid.UUID, handle string, now time.Time) (bool, error) {
	u, err := q.GetUserForUpdate(ctx, id)
	if err != nil || u.Handle == handle {
		return false, err
	}
	if u.HandleChangedAt != nil {
		if next := u.HandleChangedAt.Add(HandleEvery); now.Before(next) {
			return false, httpx.Unprocessable("handle-changed-recently", "Username changed recently",
				"you can change your username once every 30 days; next on "+next.Format("2 January 2006"))
		}
	}
	taken, err := q.HandleTaken(ctx, store.HandleTakenParams{Handle: handle, ID: id})
	if err != nil {
		return false, err
	}
	if taken {
		return false, handleTaken()
	}
	if err := q.HoldHandle(ctx, store.HoldHandleParams{Handle: u.Handle, UserID: id, HeldUntil: now.Add(HandleEvery)}); err != nil {
		return false, err
	}
	_, err = q.SetHandle(ctx, store.SetHandleParams{ID: id, Handle: handle, At: now})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" { // someone took it just now
		return false, handleTaken()
	}
	return err == nil, err
}

// PhotoStore keeps profile photos where the media gateway serves them.
type PhotoStore interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Remove(ctx context.Context, key string) error
}

// PhotoKey is where a profile photo is stored, under the media bucket.
func PhotoKey(user, photo uuid.UUID) string {
	return "profiles/" + user.String() + "/" + photo.String() + ".jpg"
}

// WithPhotos turns on profile photo uploads.
func WithPhotos(p PhotoStore) Option { return func(s *service) { s.photos = p } }

// PhotoService manages profile photos.
type PhotoService interface {
	// SetPhoto stores the caller's photo (JPEG or PNG), cut to a square and
	// re-encoded without metadata, in place of the old one.
	SetPhoto(ctx context.Context, data []byte) (User, error)
	// RemovePhoto goes back to initials.
	RemovePhoto(ctx context.Context) error
	// ClearPhoto removes anyone's photo. The caller checks who may.
	ClearPhoto(ctx context.Context, id uuid.UUID) error
}

func (s *service) SetPhoto(ctx context.Context, data []byte) (User, error) {
	if s.photos == nil {
		return User{}, httpx.Unprocessable("photos-unavailable", "Photos unavailable", "this server has no media storage configured")
	}
	me, err := s.Me(ctx) // the profile exists from here on
	if err != nil {
		return User{}, err
	}
	jpg, err := images.Square(data, PhotoSide)
	if errors.Is(err, images.ErrInvalid) {
		return User{}, httpx.Validation("", httpx.FieldError{Field: "body", Message: images.InvalidMessage})
	}
	if err != nil {
		return User{}, err
	}
	photo := uuid.New()
	if err := s.photos.Put(ctx, PhotoKey(me.ID, photo), jpg, "image/jpeg"); err != nil {
		return User{}, err
	}
	u, err := s.swapPhoto(ctx, me.ID, uuid.NullUUID{UUID: photo, Valid: true})
	if err != nil {
		_ = s.photos.Remove(context.WithoutCancel(ctx), PhotoKey(me.ID, photo))
	}
	return u, err
}

func (s *service) RemovePhoto(ctx context.Context) error {
	me, err := s.Me(ctx)
	if err != nil {
		return err
	}
	return s.ClearPhoto(ctx, me.ID)
}

func (s *service) ClearPhoto(ctx context.Context, id uuid.UUID) error {
	_, err := s.swapPhoto(ctx, id, uuid.NullUUID{})
	return err
}

// swapPhoto points the profile at a new photo, or none, and then deletes
// the old file.
func (s *service) swapPhoto(ctx context.Context, id uuid.UUID, photo uuid.NullUUID) (User, error) {
	var old uuid.NullUUID
	var u store.UsersUser
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetUserForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		old = cur.Photo
		u, err = q.SetPhoto(ctx, store.SetPhotoParams{ID: id, Photo: photo})
		return err
	})
	if err != nil {
		return User{}, err
	}
	if old.Valid && s.photos != nil {
		if err := s.photos.Remove(ctx, PhotoKey(id, old.UUID)); err != nil {
			return User{}, err
		}
	}
	return toUser(u), nil
}
