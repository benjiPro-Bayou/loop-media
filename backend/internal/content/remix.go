package content

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/content/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Remix kinds and layouts (ADR 0047).
const (
	RemixDuet   = "duet"
	RemixStitch = "stitch"

	LayoutSide  = "side"
	LayoutStack = "stack"
	LayoutReact = "react"

	MinStitchMS     = 1000
	MaxStitchMS     = 5000
	DefaultStitchMS = 5000
)

// Remix asks the media pipeline to join an upload with another
// published video: side by side, stacked or as a reaction (Duet), or
// after its first seconds (Stitch).
type Remix struct {
	Of       uuid.UUID `json:"-"`
	Kind     string    `json:"kind"`
	Layout   string    `json:"layout,omitempty"`
	Swap     bool      `json:"swap,omitempty"`
	StitchMS int32     `json:"stitch_ms,omitempty"`
}

// RemixRef is shown on a remix: the video it answers and how.
type RemixRef struct {
	Of   uuid.UUID
	Kind string
}

// BlockedFunc says whether either user blocks the other.
type BlockedFunc func(ctx context.Context, a, b uuid.UUID) (bool, error)

func (r Remix) clean() Remix {
	switch r.Kind {
	case RemixStitch:
		r.Layout, r.Swap = "", false
		if r.StitchMS == 0 {
			r.StitchMS = DefaultStitchMS
		}
		r.StitchMS = min(max(r.StitchMS, MinStitchMS), MaxStitchMS)
	default:
		r.Kind, r.StitchMS = RemixDuet, 0
		if r.Layout != LayoutStack && r.Layout != LayoutReact {
			r.Layout = LayoutSide
		}
	}
	return r
}

func remixUnavailable() error {
	return httpx.Unprocessable("remix-unavailable", "Video unavailable", "the video does not exist or is no longer published")
}

// checkRemix applies the source video's and its creator's choices: only
// published videos for everyone with Duet and Stitch on, by a creator
// whose privacy setting lets the caller, and with no block either way.
// A creator may always remix their own videos.
func (s *service) checkRemix(ctx context.Context, viewer uuid.UUID, r Remix) (Remix, []byte, error) {
	r = r.clean()
	v, err := s.q.GetVideo(ctx, r.Of)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (v.State != store.ContentVideoStatePublished || v.MediaPrefix == nil)) {
		return r, nil, remixUnavailable()
	}
	if err != nil {
		return r, nil, err
	}
	if v.CreatorID != viewer {
		if v.Audience != AudienceEveryone {
			return r, nil, remixUnavailable()
		}
		if ok, err := s.mayWatch(ctx, v, viewer); err != nil {
			return r, nil, err
		} else if !ok {
			return r, nil, remixUnavailable()
		}
		if s.cfg.Blocked != nil {
			blocked, err := s.cfg.Blocked(ctx, v.CreatorID, viewer)
			if err != nil {
				return r, nil, err
			}
			if blocked {
				return r, nil, remixUnavailable()
			}
		}
		ok, err := s.remixAllowed(ctx, v, viewer, r.Kind)
		if err != nil {
			return r, nil, err
		}
		if !ok {
			what := "Duet"
			if r.Kind == RemixStitch {
				what = "Stitch"
			}
			return r, nil, httpx.Unprocessable("remix-not-allowed", what+" not allowed", "the creator does not allow "+what+" with this video")
		}
	}
	b, err := json.Marshal(r)
	return r, b, err
}

func (s *service) remixAllowed(ctx context.Context, v store.ContentVideo, viewer uuid.UUID, kind string) (bool, error) {
	if !v.AllowDuet {
		return false, nil
	}
	if s.cfg.Settings == nil {
		return true, nil
	}
	set, err := s.cfg.Settings(ctx, v.CreatorID)
	if err != nil {
		return false, err
	}
	who := set.Privacy.Duet
	if kind == RemixStitch {
		who = set.Privacy.Stitch
	}
	switch who {
	case users.NoOne:
		return false, nil
	case users.Friends:
		if s.cfg.Friends == nil {
			return false, nil
		}
		return s.cfg.Friends(ctx, v.CreatorID, viewer)
	}
	return true, nil
}

// remixPayload is video.uploaded's "remix": the join plus where the
// worker finds the source's renditions. A source that is no longer
// published is left out: the upload is then published on its own.
func remixPayload(ctx context.Context, q *store.Queries, v store.ContentVideo) (map[string]any, error) {
	if !v.RemixOf.Valid || len(v.Remix) == 0 {
		return nil, nil
	}
	src, err := q.GetVideo(ctx, v.RemixOf.UUID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if src.State != store.ContentVideoStatePublished || src.MediaPrefix == nil {
		return nil, nil
	}
	var m map[string]any
	if err := json.Unmarshal(v.Remix, &m); err != nil {
		return nil, err
	}
	m["source_prefix"] = *src.MediaPrefix
	return m, nil
}

func remixRef(v store.ContentVideo) *RemixRef {
	if !v.RemixOf.Valid || len(v.Remix) == 0 {
		return nil
	}
	var r Remix
	if json.Unmarshal(v.Remix, &r) != nil {
		return nil
	}
	return &RemixRef{Of: v.RemixOf.UUID, Kind: r.Kind}
}
