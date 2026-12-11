// Package feed builds the caller's feed. In this release it lists the
// newest published videos through the content module's Service, with
// sponsored videos placed between them (ADR 0019); ranking moves to
// feed-service later without changing this interface.
package feed

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/ads"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Item is one feed entry: a video, sponsored when Promotion is set.
type Item struct {
	Video     content.Video
	Promotion *Promotion
}

// Promotion marks a sponsored video.
type Promotion struct {
	CampaignID     uuid.UUID
	AdvertiserName string
	LandingURL     string
}

// Service is the feed module's public interface.
type Service interface {
	// Feed returns a page of published videos, newest first. Sponsored
	// videos are added between them and do not count toward limit or the
	// cursor.
	Feed(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Item], error)
}

// ReportCounter counts open reports per video (moderation).
type ReportCounter interface {
	OpenReports(ctx context.Context, targets []uuid.UUID) (map[uuid.UUID]int64, error)
}

// Deps are the optional modules the feed asks. Without Ads there are no
// ads; without Reports no ad is placed (brand safety cannot be checked).
type Deps struct {
	Ads     ads.Server
	Reports ReportCounter
}

// New returns a feed backed by the content module.
func New(videos content.Service, deps Deps) Service { return &service{videos: videos, deps: deps} }

type service struct {
	videos content.Service
	deps   Deps
}

func (s *service) Feed(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Item], error) {
	page, err := s.videos.ListPublished(ctx, after, limit)
	if err != nil {
		return httpx.Page[Item]{}, err
	}
	out := httpx.Page[Item]{NextCursor: page.NextCursor, Items: make([]Item, 0, len(page.Items)+len(page.Items)/ads.AdEvery)}
	slots := slotsFor(len(page.Items))
	var cands []ads.Placement
	var viewer ads.Viewer
	var open map[uuid.UUID]int64
	now := time.Now()
	if slots > 0 && s.deps.Ads != nil && s.deps.Reports != nil {
		p, err := authz.FromContext(ctx)
		if err != nil {
			return httpx.Page[Item]{}, err
		}
		if age, ok := p.Age(now); ok {
			viewer = ads.Viewer{UserID: p.UserID, Age: age, Country: p.Country}
			// Extra candidates, since a slot may refuse one (brand safety).
			if cands, err = s.deps.Ads.Candidates(ctx, viewer, slots*2, now); err != nil {
				return httpx.Page[Item]{}, err
			}
		}
		if len(cands) > 0 {
			ids := make([]uuid.UUID, len(page.Items))
			for i, v := range page.Items {
				ids[i] = v.ID
			}
			if open, err = s.deps.Reports.OpenReports(ctx, ids); err != nil {
				return httpx.Page[Item]{}, err
			}
		}
	}
	for i, v := range page.Items {
		out.Items = append(out.Items, Item{Video: v})
		if len(cands) == 0 || !isSlot(i, len(page.Items)) {
			continue
		}
		before, next := page.Items[i], page.Items[i+1]
		// Brand safety (OQ-A2): no ad next to a video with open reports.
		if open[before.ID] > 0 || open[next.ID] > 0 {
			continue
		}
		near := append(hashtags(before.Caption), hashtags(next.Caption)...)
		for j, c := range cands {
			if c.VideoID == before.ID || c.VideoID == next.ID || slices.ContainsFunc(c.ExcludedTags, func(t string) bool { return slices.Contains(near, t) }) {
				continue
			}
			ad, err := s.videos.Get(ctx, c.VideoID)
			if err != nil && !httpx.IsStatus(err, 404) {
				return httpx.Page[Item]{}, err
			}
			cands = slices.Delete(cands, j, j+1)
			if err != nil || ad.State != content.StatePublished {
				break // that campaign's video is gone; try again at the next slot
			}
			if err := s.deps.Ads.Served(ctx, viewer, c, now); err != nil {
				return httpx.Page[Item]{}, err
			}
			out.Items = append(out.Items, Item{Video: ad, Promotion: &Promotion{CampaignID: c.CampaignID, AdvertiserName: c.AdvertiserName, LandingURL: c.LandingURL}})
			break
		}
	}
	return out, nil
}

// slotsFor is how many ad slots a page of n videos has: one after every
// AdEvery videos, between two videos of the page (never at its end).
func slotsFor(n int) int {
	if n <= ads.AdEvery {
		return 0
	}
	return (n - 1) / ads.AdEvery
}

func isSlot(i, n int) bool { return (i+1)%ads.AdEvery == 0 && i+1 < n }

// hashtags returns the lowercase hashtags in a caption.
func hashtags(caption string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(caption, func(r rune) bool { return unicode.IsSpace(r) }) {
		for _, part := range strings.Split(f, "#")[1:] {
			t := strings.TrimRightFunc(strings.ToLower(part), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' })
			if t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}
