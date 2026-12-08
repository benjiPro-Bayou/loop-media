// Package social owns comments (and later follows and blocks). It checks
// video visibility through the content module's Service.
package social

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/social/store"
)

// Comment is a comment on a video.
type Comment struct {
	ID        uuid.UUID
	VideoID   uuid.UUID
	AuthorID  uuid.UUID
	Body      string
	CreatedAt time.Time
}

// MaxCommentRunes is the longest comment accepted.
const MaxCommentRunes = 2000

// Service is the social module's public interface.
type Service interface {
	CreateComment(ctx context.Context, videoID uuid.UUID, body string) (Comment, error)
	ListComments(ctx context.Context, videoID uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Comment], error)
}

// New returns the PostgreSQL-backed service.
func New(pool *pgxpool.Pool, videos content.Service) Service {
	return &service{pool: pool, q: store.New(pool), videos: videos}
}

type service struct {
	pool   *pgxpool.Pool
	q      *store.Queries
	videos content.Service
}

func toComment(c store.SocialComment) Comment {
	return Comment{ID: c.ID, VideoID: c.VideoID, AuthorID: c.AuthorID, Body: c.Body, CreatedAt: c.CreatedAt}
}

func (s *service) CreateComment(ctx context.Context, videoID uuid.UUID, body string) (Comment, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Comment{}, err
	}
	body = strings.TrimSpace(body)
	if body == "" || utf8.RuneCountInString(body) > MaxCommentRunes {
		return Comment{}, httpx.Validation("", httpx.FieldError{Field: "body", Message: "must be 1 to 2000 characters"})
	}
	v, err := s.videos.Get(ctx, videoID)
	if err != nil {
		return Comment{}, err
	}
	if v.State != content.StatePublished {
		return Comment{}, httpx.Conflict("comments open when the video is published")
	}
	var out Comment
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		c, err := s.q.WithTx(tx).InsertComment(ctx, store.InsertCommentParams{
			ID: uuid.New(), VideoID: videoID, AuthorID: p.UserID, Body: body,
		})
		if err != nil {
			return err
		}
		if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectCommentCreated, Payload: map[string]any{
			"comment_id": c.ID, "video_id": c.VideoID, "author_id": c.AuthorID, "creator_id": v.CreatorID,
		}}); err != nil {
			return err
		}
		out = toComment(c)
		return nil
	})
	return out, err
}

func (s *service) ListComments(ctx context.Context, videoID uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Comment], error) {
	if _, err := s.videos.Get(ctx, videoID); err != nil {
		return httpx.Page[Comment]{}, err
	}
	arg := store.ListCommentsParams{VideoID: videoID, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListComments(ctx, arg)
	if err != nil {
		return httpx.Page[Comment]{}, err
	}
	cs := make([]Comment, len(rows))
	for i, r := range rows {
		cs[i] = toComment(r)
	}
	return httpx.BuildPage(cs, limit, func(c Comment) httpx.Cursor { return httpx.Cursor{At: c.CreatedAt, ID: c.ID} }), nil
}
