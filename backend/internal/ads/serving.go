package ads

import (
	"context"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/ads/store"
)

// Ad serving defaults (OQ-A3, ADR 0019): at most one ad per AdEvery feed
// videos, each campaign at most DailyCap times a day per user, ads only for
// viewers 18 or older whose age and country are known.
const (
	AdEvery       = 8
	DailyCap      = 3
	MinViewerAge  = 18
	ImpressionTTL = 30 * 24 * time.Hour
	MaxExcluded   = 20
)

var tagWord = regexp.MustCompile(`^[\p{L}\p{N}_]{1,50}$`)

// Placement is a campaign chosen for one feed slot.
type Placement struct {
	CampaignID     uuid.UUID
	VideoID        uuid.UUID
	AdvertiserName string
	LandingURL     string
	// ExcludedTags: the ad must not sit next to a video with these hashtags.
	ExcludedTags []string
}

// Viewer is who an ad is for.
type Viewer struct {
	UserID  uuid.UUID
	Age     int
	Country string
}

// Server picks ads for the feed. It needs no role: any signed-in viewer
// gets ads, within the targeting and caps.
type Server interface {
	// Candidates returns up to n campaigns that may be shown to v today,
	// least seen first. Nothing is recorded until Served.
	Candidates(ctx context.Context, v Viewer, n int, now time.Time) ([]Placement, error)
	// Served records that p was shown to v (counts toward DailyCap).
	Served(ctx context.Context, v Viewer, p Placement, now time.Time) error
	// PurgeImpressions drops impression counts older than ImpressionTTL.
	PurgeImpressions(ctx context.Context, now time.Time) (int64, error)
}

// NewServer returns the PostgreSQL-backed ad server.
func NewServer(pool *pgxpool.Pool) Server { return &server{q: store.New(pool)} }

type server struct{ q *store.Queries }

func (s *server) Candidates(ctx context.Context, v Viewer, n int, now time.Time) ([]Placement, error) {
	if n <= 0 || v.Age < MinViewerAge || v.Country == "" {
		return nil, nil
	}
	rows, err := s.q.ServableCampaigns(ctx, store.ServableCampaignsParams{UserID: v.UserID, Today: date(now.UTC()), Country: v.Country,
		Age: int32(min(v.Age, 200)), DailyCap: DailyCap, RowLimit: int32(min(n, 50))}) // #nosec G115 -- clamped
	if err != nil {
		return nil, err
	}
	out := make([]Placement, len(rows))
	for i, r := range rows {
		out[i] = Placement{CampaignID: r.ID, VideoID: r.VideoID, AdvertiserName: r.AdvertiserName, LandingURL: r.LandingUrl, ExcludedTags: r.ExcludedTags}
	}
	return out, nil
}

func (s *server) Served(ctx context.Context, v Viewer, p Placement, now time.Time) error {
	return s.q.RecordImpression(ctx, store.RecordImpressionParams{CampaignID: p.CampaignID, UserID: v.UserID, Day: date(now.UTC())})
}

func (s *server) PurgeImpressions(ctx context.Context, now time.Time) (int64, error) {
	return s.q.PurgeImpressions(ctx, date(now.Add(-ImpressionTTL).UTC()))
}
