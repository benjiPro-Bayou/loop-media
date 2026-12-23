// Package search indexes public profiles and published videos in
// OpenSearch from events, and answers search queries. The index is a copy:
// results are checked against the owning modules before they are shown.
package search

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Index names. A version suffix lets a new mapping be built beside the
// old one later.
const (
	UsersIndex  = "loop-users-v1"
	VideosIndex = "loop-videos-v1"
	// MaxQueryRunes is the longest search text.
	MaxQueryRunes = 100
)

// Subjects are the events the indexer consumes.
var Subjects = []string{events.SubjectUserCreated, events.SubjectUserErased, events.SubjectVideoPublished, events.SubjectVideoRemoved, events.SubjectVideoHeld}

// Service is the search module's public interface.
type Service interface {
	// Handle indexes one event. Idempotent.
	Handle(ctx context.Context, id uuid.UUID, subject string, payload []byte) error
	// Users finds profiles by handle or name, newest first.
	Users(ctx context.Context, q string, after *httpx.Cursor, limit int) (httpx.Page[users.User], error)
	// Videos finds published videos by caption or hashtag, newest first.
	Videos(ctx context.Context, q string, after *httpx.Cursor, limit int) (httpx.Page[content.Video], error)
	// Hashtags ranks hashtags by published videos using them since
	// since, most used first (Discover trends, ADR 0041).
	Hashtags(ctx context.Context, since time.Time, limit int) ([]TagCount, error)
}

// TagCount is a hashtag (without '#') and how many videos used it.
type TagCount struct {
	Tag    string
	Videos int64
}

// Blocks answers whether either of two users has blocked the other
// (social.Service does).
type Blocks interface {
	Blocked(ctx context.Context, a, b uuid.UUID) (bool, error)
}

// New returns the OpenSearch-backed service. Results leave out people the
// caller blocked or who blocked the caller, and their videos.
func New(c *Client, people users.Service, videos content.Service, blocks Blocks) Service {
	return &service{c: c, users: people, videos: videos, blocks: blocks}
}

type service struct {
	c      *Client
	users  users.Service
	videos content.Service
	blocks Blocks
}

// hidden reports whether caller and other have blocked each other, either
// way; answers are kept for one search request.
func (s *service) hidden(ctx context.Context, seen map[uuid.UUID]bool, caller, other uuid.UUID) (bool, error) {
	if other == caller {
		return false, nil
	}
	if b, ok := seen[other]; ok {
		return b, nil
	}
	b, err := s.blocks.Blocked(ctx, caller, other)
	if err != nil {
		return false, err
	}
	seen[other] = b
	return b, nil
}

// EnsureIndexes creates the indexes with their mappings if missing.
func EnsureIndexes(ctx context.Context, c *Client) error {
	text := map[string]any{"type": "text", "analyzer": "standard"}
	mappings := map[string]map[string]any{
		UsersIndex: {"properties": map[string]any{
			"handle":       map[string]any{"type": "text", "fields": map[string]any{"raw": map[string]any{"type": "keyword"}}},
			"display_name": text,
			"at":           map[string]any{"type": "date"},
			"id":           map[string]any{"type": "keyword"},
		}},
		VideosIndex: {"properties": map[string]any{
			"caption":    text,
			"tags":       map[string]any{"type": "keyword"},
			"creator_id": map[string]any{"type": "keyword"},
			"at":         map[string]any{"type": "date"},
			"id":         map[string]any{"type": "keyword"},
		}},
	}
	for name, m := range mappings {
		// 400 resource_already_exists_exception is fine.
		if _, err := c.do(ctx, "PUT", "/"+name, map[string]any{"mappings": m}, nil, 400); err != nil {
			return err
		}
	}
	return nil
}

type eventPayload struct {
	UserID      uuid.UUID `json:"user_id"`
	Handle      string    `json:"handle"`
	DisplayName string    `json:"display_name"`
	CreatedAt   time.Time `json:"created_at"`
	VideoID     uuid.UUID `json:"video_id"`
	CreatorID   uuid.UUID `json:"creator_id"`
	Caption     string    `json:"caption"`
	PublishedAt time.Time `json:"published_at"`
	// Audience of a video (ADR 0045): only videos for everyone are found.
	Audience string `json:"audience"`
}

// hashtags returns the lower-cased #tags in a caption, without the '#'.
func hashtags(caption string) []string {
	var tags []string
	for _, w := range strings.FieldsFunc(caption, func(r rune) bool { return r == ' ' || r == '\n' || r == '\t' || r == ',' || r == '.' }) {
		if len(w) > 1 && w[0] == '#' {
			tags = append(tags, strings.ToLower(w[1:]))
		}
	}
	return tags
}

func (s *service) Handle(ctx context.Context, _ uuid.UUID, subject string, body []byte) error {
	var p eventPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil // malformed: skip
	}
	switch subject {
	case events.SubjectUserCreated:
		at := p.CreatedAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		_, err := s.c.do(ctx, "PUT", "/"+UsersIndex+"/_doc/"+p.UserID.String(), map[string]any{
			"id": p.UserID, "handle": p.Handle, "display_name": p.DisplayName, "at": at,
		}, nil)
		return err
	case events.SubjectUserErased:
		_, err := s.c.do(ctx, "DELETE", "/"+UsersIndex+"/_doc/"+p.UserID.String(), nil, nil, 404)
		return err
	case events.SubjectVideoPublished:
		if p.Audience != "" && p.Audience != "everyone" {
			_, err := s.c.do(ctx, "DELETE", "/"+VideosIndex+"/_doc/"+p.VideoID.String(), nil, nil, 404)
			return err
		}
		at := p.PublishedAt
		if at.IsZero() {
			at = time.Now().UTC()
		}
		_, err := s.c.do(ctx, "PUT", "/"+VideosIndex+"/_doc/"+p.VideoID.String(), map[string]any{
			"id": p.VideoID, "creator_id": p.CreatorID, "caption": p.Caption, "tags": hashtags(p.Caption), "at": at,
		}, nil)
		return err
	case events.SubjectVideoRemoved, events.SubjectVideoHeld:
		// A held video (ADR 0057) comes back with video.published on release.
		_, err := s.c.do(ctx, "DELETE", "/"+VideosIndex+"/_doc/"+p.VideoID.String(), nil, nil, 404)
		return err
	}
	return nil
}

func cleanQuery(q string) (string, error) {
	q = strings.TrimSpace(q)
	if n := utf8.RuneCountInString(q); n < 1 || n > MaxQueryRunes {
		return "", httpx.Validation("", httpx.FieldError{Field: "q", Message: "must be 1 to 100 characters"})
	}
	return q, nil
}

type hit struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

// find runs a query sorted newest first and returns the matching IDs
// (limit+1, to tell whether another page follows).
func (s *service) find(ctx context.Context, index string, query map[string]any, after *httpx.Cursor, limit int) ([]hit, error) {
	body := map[string]any{
		"size":    httpx.RowLimit(limit),
		"query":   query,
		"sort":    []any{map[string]any{"at": "desc"}, map[string]any{"id": "desc"}},
		"_source": []string{"id", "at"},
	}
	if after != nil {
		body["search_after"] = []any{after.At.UnixMilli(), after.ID.String()}
	}
	var res struct {
		Hits struct {
			Hits []struct {
				Source hit `json:"_source"`
			} `json:"hits"`
		} `json:"hits"`
	}
	if _, err := s.c.do(ctx, "POST", "/"+index+"/_search", body, &res); err != nil {
		return nil, err
	}
	out := make([]hit, len(res.Hits.Hits))
	for i, h := range res.Hits.Hits {
		out[i] = h.Source
	}
	return out, nil
}

// page builds a page from hits, keeping only items the owning module
// still returns (fetch reports false for gone or hidden ones). The cursor
// follows the index order, so skipped items do not end paging early.
func page[T any](hits []hit, limit int, fetch func(uuid.UUID) (T, bool, error)) (httpx.Page[T], error) {
	more := len(hits) > limit
	if more {
		hits = hits[:limit]
	}
	items := make([]T, 0, len(hits))
	for _, h := range hits {
		id, err := uuid.Parse(h.ID)
		if err != nil {
			continue
		}
		v, ok, err := fetch(id)
		if err != nil {
			return httpx.Page[T]{}, err
		}
		if ok {
			items = append(items, v)
		}
	}
	out := httpx.Page[T]{Items: items}
	if more {
		last := hits[len(hits)-1]
		id, _ := uuid.Parse(last.ID)
		next := httpx.EncodeCursor(httpx.Cursor{At: last.At, ID: id})
		out.NextCursor = &next
	}
	return out, nil
}

func (s *service) Users(ctx context.Context, q string, after *httpx.Cursor, limit int) (httpx.Page[users.User], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[users.User]{}, err
	}
	q, err = cleanQuery(q)
	if err != nil {
		return httpx.Page[users.User]{}, err
	}
	query := map[string]any{"bool": map[string]any{
		"should": []any{
			map[string]any{"multi_match": map[string]any{"query": q, "fields": []string{"handle", "display_name"}, "fuzziness": "AUTO"}},
			map[string]any{"prefix": map[string]any{"handle.raw": strings.ToLower(strings.TrimPrefix(q, "@"))}},
		},
		"minimum_should_match": 1,
	}}
	hits, err := s.find(ctx, UsersIndex, query, after, limit)
	if err != nil {
		return httpx.Page[users.User]{}, err
	}
	seen := map[uuid.UUID]bool{}
	return page(hits, limit, func(id uuid.UUID) (users.User, bool, error) {
		if h, err := s.hidden(ctx, seen, p.UserID, id); err != nil || h {
			return users.User{}, false, err
		}
		u, err := s.users.Get(ctx, id)
		if httpx.IsStatus(err, 404) {
			return u, false, nil
		}
		return u, err == nil, err
	})
}

func (s *service) Videos(ctx context.Context, q string, after *httpx.Cursor, limit int) (httpx.Page[content.Video], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[content.Video]{}, err
	}
	q, err = cleanQuery(q)
	if err != nil {
		return httpx.Page[content.Video]{}, err
	}
	var query map[string]any
	if strings.HasPrefix(q, "#") && !strings.ContainsAny(q, " \t") {
		query = map[string]any{"term": map[string]any{"tags": strings.ToLower(q[1:])}}
	} else {
		query = map[string]any{"match": map[string]any{"caption": map[string]any{"query": q, "fuzziness": "AUTO"}}}
	}
	hits, err := s.find(ctx, VideosIndex, query, after, limit)
	if err != nil {
		return httpx.Page[content.Video]{}, err
	}
	seen := map[uuid.UUID]bool{}
	return page(hits, limit, func(id uuid.UUID) (content.Video, bool, error) {
		v, err := s.videos.Get(ctx, id)
		if httpx.IsStatus(err, 404) {
			return v, false, nil
		}
		// Only published videos are listed, even to their creator.
		if err != nil || v.State != content.StatePublished {
			return v, false, err
		}
		h, err := s.hidden(ctx, seen, p.UserID, v.CreatorID)
		return v, err == nil && !h, err
	})
}

func (s *service) Hashtags(ctx context.Context, since time.Time, limit int) ([]TagCount, error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return nil, err
	}
	body := map[string]any{
		"size":  0,
		"query": map[string]any{"range": map[string]any{"at": map[string]any{"gte": since.UTC().Format(time.RFC3339)}}},
		"aggs":  map[string]any{"tags": map[string]any{"terms": map[string]any{"field": "tags", "size": min(max(limit, 1), 50)}}},
	}
	var res struct {
		Aggregations struct {
			Tags struct {
				Buckets []struct {
					Key   string `json:"key"`
					Count int64  `json:"doc_count"`
				} `json:"buckets"`
			} `json:"tags"`
		} `json:"aggregations"`
	}
	if _, err := s.c.do(ctx, "POST", "/"+VideosIndex+"/_search", body, &res); err != nil {
		return nil, err
	}
	out := make([]TagCount, 0, len(res.Aggregations.Tags.Buckets))
	for _, b := range res.Aggregations.Tags.Buckets {
		out = append(out, TagCount{Tag: b.Key, Videos: b.Count})
	}
	return out, nil
}
