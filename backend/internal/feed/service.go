// Package feed builds the caller's For You feed: recent published videos
// ranked for the viewer (ADR 0056), then older ones newest first, with
// sponsored videos placed between them (ADR 0019).
package feed

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/ads"
	"github.com/benjipro-bayou/loop-media/backend/internal/analytics"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/social"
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
	// Feed returns a page of the caller's feed. cursor is the opaque
	// next_cursor of the previous page (nil for the first). Sponsored
	// videos are added between the videos and do not count toward limit.
	Feed(ctx context.Context, cursor *string, limit int) (httpx.Page[Item], error)
}

// ReportCounter counts open reports per video (moderation).
type ReportCounter interface {
	OpenReports(ctx context.Context, targets []uuid.UUID) (map[uuid.UUID]int64, error)
}

// Deps are the optional modules the feed asks. Without Ads there are no
// ads; without Reports no ad is placed (brand safety cannot be checked).
// Without Ranking the feed is newest first.
type Deps struct {
	Ads     ads.Server
	Reports ReportCounter
	Ranking *Ranking
}

// Ranking holds what the For You ranking reads (ADR 0056).
type Ranking struct {
	Social SocialSignals
	Views  ViewSignals
	// Prefs returns the caller's feed preferences; nil means none.
	Prefs func(ctx context.Context) (Prefs, error)
	// ShareFor lets scrolls that start within this long of each other use
	// the same candidates and counts (one query set for many viewers). A
	// video published meanwhile shows on the next scroll. 0 = never share.
	ShareFor time.Duration
	// Now is the clock (tests); nil means time.Now.
	Now func() time.Time
	// Off, when set and true, serves newest first instead (a switch that
	// can change while running).
	Off func() bool
}

// SocialSignals is the part of the social module ranking reads.
type SocialSignals interface {
	EngagementAsOf(ctx context.Context, ids []uuid.UUID, asOf time.Time) (map[uuid.UUID]social.Engagement, error)
	FollowingAsOf(ctx context.Context, follower uuid.UUID, asOf time.Time) ([]uuid.UUID, error)
	BlockedIDs(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error)
}

// ViewSignals is the part of the analytics module ranking reads.
type ViewSignals interface {
	ViewStatsAsOf(ctx context.Context, ids []uuid.UUID, asOf time.Time) (map[uuid.UUID]analytics.ViewStats, error)
	SeenBy(ctx context.Context, viewer uuid.UUID, since, asOf time.Time) ([]uuid.UUID, error)
}

// Prefs are the viewer's own feed settings.
type Prefs struct {
	Languages []string
	Interests []string
	Topics    map[string]int
}

// New returns a feed backed by the content module.
func New(videos content.Service, deps Deps) Service {
	return &service{videos: videos, deps: deps, snaps: map[int64]*snapshot{}}
}

type service struct {
	videos content.Service
	deps   Deps

	mu    sync.Mutex
	snaps map[int64]*snapshot // by asOf in ms
}

// snapshot is one scroll's candidates and their counts at asOf.
type snapshot struct {
	asOf   time.Time
	made   time.Time
	pool   []content.Video
	sigs   map[uuid.UUID]Signals
	ready  chan struct{}
	err    error
	capped bool
}

// snapshotKeep is how long a snapshot is kept for later pages.
const snapshotKeep = 10 * time.Minute

// cursor is the feed's own page position: a ranked scroll (AsOf, Offset)
// or, once that runs out, time order (After).
type cursor struct {
	V      int           `json:"v"`
	AsOf   int64         `json:"a,omitempty"` // unix ms
	Offset int           `json:"o,omitempty"`
	After  *httpx.Cursor `json:"c,omitempty"`
}

func encode(c cursor) *string {
	c.V = 2
	b, _ := json.Marshal(c)
	s := base64.RawURLEncoding.EncodeToString(b)
	return &s
}

func decode(s *string) (*cursor, error) {
	if s == nil || *s == "" {
		return nil, nil
	}
	if raw, err := base64.RawURLEncoding.DecodeString(*s); err == nil {
		var c cursor
		if json.Unmarshal(raw, &c) == nil && c.V == 2 && (c.After != nil || (c.AsOf > 0 && c.Offset > 0)) {
			return &c, nil
		}
	}
	// A cursor from before ranking (or from the time-order pages).
	after, err := httpx.DecodeCursor(s)
	if err != nil {
		return nil, err
	}
	return &cursor{After: after}, nil
}

func (s *service) Feed(ctx context.Context, raw *string, limit int) (httpx.Page[Item], error) {
	cur, err := decode(raw)
	if err != nil {
		return httpx.Page[Item]{}, err
	}
	var vids []content.Video
	var next *string
	if r := s.deps.Ranking; r != nil && (r.Off == nil || !r.Off()) && (cur == nil || cur.After == nil) {
		vids, next, err = s.ranked(ctx, r, cur, limit)
	} else {
		var after *httpx.Cursor
		if cur != nil {
			after = cur.After
		}
		var page httpx.Page[content.Video]
		page, err = s.videos.ListPublished(ctx, after, limit)
		vids, next = page.Items, page.NextCursor
	}
	if err != nil {
		return httpx.Page[Item]{}, err
	}
	items, err := s.withAds(ctx, vids)
	return httpx.Page[Item]{Items: items, NextCursor: next}, err
}

// ranked returns one page of the ranked scroll.
func (s *service) ranked(ctx context.Context, r *Ranking, cur *cursor, limit int) ([]content.Video, *string, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now
	if r.Now != nil {
		now = r.Now
	}
	var asOf time.Time
	offset := 0
	if cur != nil {
		asOf, offset = time.UnixMilli(cur.AsOf).UTC(), cur.Offset
		if asOf.After(now().Add(time.Minute)) {
			return nil, nil, httpx.Validation("", httpx.FieldError{Field: "cursor", Message: "is not a valid cursor"})
		}
	}
	snap, err := s.snapshot(ctx, r, asOf, now())
	if err != nil {
		return nil, nil, err
	}
	viewer, err := s.viewer(ctx, r, p, snap.asOf)
	if err != nil {
		return nil, nil, err
	}
	order := Rank(snap.pool, snap.sigs, viewer, snap.asOf)
	if offset >= len(order) {
		return nil, s.older(snap), nil
	}
	end := min(offset+limit, len(order))
	next := encode(cursor{AsOf: snap.asOf.UnixMilli(), Offset: end})
	if end == len(order) {
		next = s.older(snap)
	}
	// The candidates are shared between viewers, so private accounts the
	// caller does not follow are left out here.
	page, err := s.videos.Visible(ctx, order[offset:end])
	return page, next, err
}

// older is the cursor to the time-ordered videos after a ranked pool.
func (s *service) older(snap *snapshot) *string {
	if snap.capped && len(snap.pool) > 0 {
		last := snap.pool[len(snap.pool)-1]
		return encode(cursor{After: &httpx.Cursor{At: *last.PublishedAt, ID: last.ID}})
	}
	return encode(cursor{After: &httpx.Cursor{At: snap.asOf.Add(-PoolWindow), ID: uuid.Max}})
}

// snapshot returns the candidates and counts at asOf; a zero asOf starts a
// new scroll (sharing a recent snapshot when ShareFor allows).
func (s *service) snapshot(ctx context.Context, r *Ranking, asOf, now time.Time) (*snapshot, error) {
	s.mu.Lock()
	for k, sn := range s.snaps {
		if now.Sub(sn.made) > snapshotKeep {
			delete(s.snaps, k)
		}
	}
	if asOf.IsZero() {
		for _, sn := range s.snaps {
			if r.ShareFor > 0 && now.Sub(sn.made) < r.ShareFor && (asOf.IsZero() || sn.asOf.After(asOf)) {
				asOf = sn.asOf
			}
		}
		if asOf.IsZero() {
			// Rounded up so a video published this millisecond is in.
			asOf = now.UTC().Truncate(time.Millisecond).Add(time.Millisecond)
		}
	}
	key := asOf.UnixMilli()
	sn, ok := s.snaps[key]
	if !ok {
		sn = &snapshot{asOf: asOf, made: now, ready: make(chan struct{})}
		s.snaps[key] = sn
	}
	s.mu.Unlock()
	if ok {
		select {
		case <-sn.ready:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if sn.err == nil {
			return sn, nil
		}
		return nil, sn.err
	}
	sn.err = s.load(ctx, r, sn)
	if sn.err != nil {
		s.mu.Lock()
		delete(s.snaps, key)
		s.mu.Unlock()
	}
	close(sn.ready)
	if sn.err != nil {
		return nil, sn.err
	}
	return sn, nil
}

func (s *service) load(ctx context.Context, r *Ranking, sn *snapshot) error {
	pool, err := s.videos.RankPool(ctx, sn.asOf.Add(-PoolWindow), sn.asOf, PoolSize)
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, len(pool))
	for i, v := range pool {
		ids[i] = v.ID
	}
	eng, err := r.Social.EngagementAsOf(ctx, ids, sn.asOf)
	if err != nil {
		return err
	}
	views, err := r.Views.ViewStatsAsOf(ctx, ids, sn.asOf)
	if err != nil {
		return err
	}
	sn.pool, sn.capped = pool, len(pool) >= PoolSize
	sn.sigs = make(map[uuid.UUID]Signals, len(pool))
	for _, id := range ids {
		e, v := eng[id], views[id]
		sn.sigs[id] = Signals{Likes: e.Likes, Comments: e.Comments, Saves: e.Saves, Views: v.Views, WatchedMS: v.WatchedMS}
	}
	return nil
}

// viewer gathers what ranking knows about the caller at asOf.
func (s *service) viewer(ctx context.Context, r *Ranking, p authz.Principal, asOf time.Time) (Viewer, error) {
	v := Viewer{ID: p.UserID, Following: map[uuid.UUID]bool{}, Seen: map[uuid.UUID]bool{}, Blocked: map[uuid.UUID]bool{}, Topics: map[string]int{}}
	following, err := r.Social.FollowingAsOf(ctx, p.UserID, asOf)
	if err != nil {
		return v, err
	}
	for _, id := range following {
		v.Following[id] = true
	}
	blocked, err := r.Social.BlockedIDs(ctx, p.UserID)
	if err != nil {
		return v, err
	}
	for _, id := range blocked {
		v.Blocked[id] = true
	}
	seen, err := r.Views.SeenBy(ctx, p.UserID, asOf.Add(-SeenWindow), asOf)
	if err != nil {
		return v, err
	}
	for _, id := range seen {
		v.Seen[id] = true
	}
	var prefs Prefs
	if r.Prefs != nil {
		if prefs, err = r.Prefs(ctx); err != nil {
			return v, err
		}
	}
	langs := prefs.Languages
	if len(langs) == 0 {
		langs = DefaultLanguages(p.Country)
	}
	v.Scripts = scriptsFor(langs)
	for _, in := range prefs.Interests {
		v.Interests = append(v.Interests, strings.ToLower(in))
	}
	for t, l := range prefs.Topics {
		v.Topics[strings.ToLower(t)] = l
	}
	return v, nil
}

// withAds places sponsored videos between vids.
func (s *service) withAds(ctx context.Context, vids []content.Video) ([]Item, error) {
	out := make([]Item, 0, len(vids)+len(vids)/ads.AdEvery)
	slots := slotsFor(len(vids))
	var cands []ads.Placement
	var viewer ads.Viewer
	var open map[uuid.UUID]int64
	now := time.Now()
	if slots > 0 && s.deps.Ads != nil && s.deps.Reports != nil {
		p, err := authz.FromContext(ctx)
		if err != nil {
			return nil, err
		}
		if age, ok := p.Age(now); ok {
			viewer = ads.Viewer{UserID: p.UserID, Age: age, Country: p.Country}
			// Extra candidates, since a slot may refuse one (brand safety).
			if cands, err = s.deps.Ads.Candidates(ctx, viewer, slots*2, now); err != nil {
				return nil, err
			}
		}
		if len(cands) > 0 {
			ids := make([]uuid.UUID, len(vids))
			for i, v := range vids {
				ids[i] = v.ID
			}
			if open, err = s.deps.Reports.OpenReports(ctx, ids); err != nil {
				return nil, err
			}
		}
	}
	for i, v := range vids {
		out = append(out, Item{Video: v})
		if len(cands) == 0 || !isSlot(i, len(vids)) {
			continue
		}
		before, next := vids[i], vids[i+1]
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
				return nil, err
			}
			cands = slices.Delete(cands, j, j+1)
			if err != nil || ad.State != content.StatePublished {
				break // that campaign's video is gone; try again at the next slot
			}
			if err := s.deps.Ads.Served(ctx, viewer, c, now); err != nil {
				return nil, err
			}
			out = append(out, Item{Video: ad, Promotion: &Promotion{CampaignID: c.CampaignID, AdvertiserName: c.AdvertiserName, LandingURL: c.LandingURL}})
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
