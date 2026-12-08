// Package feed builds the caller's feed. In this release it lists the
// newest published videos through the content module's Service; ranking
// moves to feed-service later without changing this interface.
package feed

import (
	"context"

	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Service is the feed module's public interface.
type Service interface {
	Feed(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[content.Video], error)
}

// New returns a feed backed by the content module.
func New(videos content.Service) Service { return &service{videos: videos} }

type service struct{ videos content.Service }

func (s *service) Feed(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[content.Video], error) {
	return s.videos.ListPublished(ctx, after, limit)
}
