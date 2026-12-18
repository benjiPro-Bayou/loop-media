// Package analytics is creator analytics (ADR 0021): video and profile
// views reported by the apps, likes, comments and new followers counted
// from events, and the overview a creator sees in the app and the studio.
// Figures are computed from PostgreSQL; a columnar store (ClickHouse in the
// architecture) replaces these tables when volume needs it.
package analytics

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/analytics/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

const (
	// Window: one view per viewer and video (or profile) per 30 minutes.
	Window = 30 * time.Minute
	// Retention of raw views.
	Retention = 90 * 24 * time.Hour
	// MaxWatch is the longest watch time one view may report.
	MaxWatch = time.Hour
	// TopShown is how many top videos an overview lists.
	TopShown = 10
)

// Sources are where a view started.
var Sources = []string{"feed", "profile", "search", "link", "other"}

// Periods are the overview lengths in days.
var Periods = []int{7, 28, 60}

// Subjects the analytics consumer reads.
var Subjects = []string{events.SubjectVideoLiked, events.SubjectCommentCreated, events.SubjectUserFollowed}

type Metric struct{ Value, Previous int64 }

type Day struct {
	Date                            time.Time
	Views, Likes, Comments, Follows int64
}

type SourceViews struct {
	Source string
	Views  int64
}

type TopVideo struct {
	VideoID    uuid.UUID
	Views      int64
	AvgWatchMs int64
}

type Overview struct {
	Days                                                    int
	From, To                                                time.Time
	VideoViews, ProfileViews, Likes, Comments, NewFollowers Metric
	AvgWatchMs                                              int64
	Daily                                                   []Day
	Sources                                                 []SourceViews
	TopVideos                                               []TopVideo
}

type Service interface {
	// RecordView counts a view of a published video by the caller. Views
	// of one's own videos are not counted.
	RecordView(ctx context.Context, videoID uuid.UUID, source string, watched time.Duration) error
	// RecordProfileView counts the caller opening someone's profile.
	RecordProfileView(ctx context.Context, userID uuid.UUID) error
	// Overview is the caller's own figures for the last `days` days (UTC),
	// with the period before for comparison.
	Overview(ctx context.Context, days int, now time.Time) (Overview, error)
	// Handle is the event consumer (likes, comments, follows).
	Handle(ctx context.Context, id uuid.UUID, subject string, body []byte) error
	// Purge deletes raw views older than Retention.
	Purge(ctx context.Context, now time.Time) (int64, error)
	// ViewCounts returns the views kept for each video (staff content
	// list). Moderators only.
	ViewCounts(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int64, error)
	// ViewStatsAsOf returns each video's views and watch time up to asOf
	// (For You feed, ADR 0056).
	ViewStatsAsOf(ctx context.Context, ids []uuid.UUID, asOf time.Time) (map[uuid.UUID]ViewStats, error)
	// SeenBy lists the videos viewer watched in (since, asOf].
	SeenBy(ctx context.Context, viewer uuid.UUID, since, asOf time.Time) ([]uuid.UUID, error)
}

// ViewStats are a video's views and total watch time.
type ViewStats struct {
	Views     int64
	WatchedMS int64
}

func New(pool *pgxpool.Pool, videos content.Service, people users.Service) Service {
	return &service{q: store.New(pool), videos: videos, users: people}
}

type service struct {
	q      *store.Queries
	videos content.Service
	users  users.Service
}

func window(t time.Time) time.Time { return t.UTC().Truncate(Window) }

func (s *service) RecordView(ctx context.Context, videoID uuid.UUID, source string, watched time.Duration) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	var fields []httpx.FieldError
	known := false
	for _, x := range Sources {
		known = known || x == source
	}
	if !known {
		fields = append(fields, httpx.FieldError{Field: "source", Message: "must be one of feed, profile, search, link, other"})
	}
	if watched < 0 || watched > MaxWatch {
		fields = append(fields, httpx.FieldError{Field: "watched_ms", Message: "must be 0 to 3600000"})
	}
	if fields != nil {
		return httpx.Validation("", fields...)
	}
	v, err := s.videos.Get(ctx, videoID)
	if err != nil {
		return err
	}
	if v.State != content.StatePublished {
		return httpx.Conflict("only published videos are counted")
	}
	if v.CreatorID == p.UserID {
		return nil
	}
	return s.q.RecordVideoView(ctx, store.RecordVideoViewParams{VideoID: videoID, CreatorID: v.CreatorID, ViewerID: p.UserID,
		WindowAt: window(time.Now()), Source: source, WatchedMs: int32(watched / time.Millisecond)}) // #nosec G115 -- at most 3,600,000
}

func (s *service) RecordProfileView(ctx context.Context, userID uuid.UUID) error {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return err
	}
	if _, err := s.users.Get(ctx, userID); err != nil {
		return err
	}
	if userID == p.UserID {
		return nil
	}
	return s.q.RecordProfileView(ctx, store.RecordProfileViewParams{ProfileID: userID, ViewerID: p.UserID, WindowAt: window(time.Now())})
}

func (s *service) Overview(ctx context.Context, days int, now time.Time) (Overview, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Overview{}, err
	}
	ok := false
	for _, d := range Periods {
		ok = ok || d == days
	}
	if !ok {
		return Overview{}, httpx.Validation("", httpx.FieldError{Field: "days", Message: "must be 7, 28 or 60"})
	}
	today := now.UTC().Truncate(24 * time.Hour)
	from := today.AddDate(0, 0, 1-days)
	to := today.AddDate(0, 0, 1)
	prev := from.AddDate(0, 0, -days)
	t, err := s.q.Totals(ctx, store.TotalsParams{CreatorID: p.UserID, FromAt: from, ToAt: to, PrevAt: prev})
	if err != nil {
		return Overview{}, err
	}
	out := Overview{Days: days, From: from, To: to,
		VideoViews: Metric{t.Views, t.ViewsPrev}, ProfileViews: Metric{t.ProfileViews, t.ProfileViewsPrev},
		Likes: Metric{t.Likes, t.LikesPrev}, Comments: Metric{t.Comments, t.CommentsPrev}, NewFollowers: Metric{t.Follows, t.FollowsPrev},
		AvgWatchMs: t.AvgWatchMs}

	byDay := make(map[time.Time]*Day, days)
	for i := 0; i < days; i++ {
		d := Day{Date: from.AddDate(0, 0, i)}
		out.Daily = append(out.Daily, d)
	}
	for i := range out.Daily {
		byDay[out.Daily[i].Date] = &out.Daily[i]
	}
	day := func(d pgtype.Date) *Day {
		return byDay[time.Date(d.Time.Year(), d.Time.Month(), d.Time.Day(), 0, 0, 0, 0, time.UTC)]
	}
	views, err := s.q.DailyViews(ctx, store.DailyViewsParams{CreatorID: p.UserID, FromAt: from, ToAt: to})
	if err != nil {
		return Overview{}, err
	}
	for _, r := range views {
		if d := day(r.Day); d != nil {
			d.Views = r.N
		}
	}
	eng, err := s.q.DailyEngagements(ctx, store.DailyEngagementsParams{CreatorID: p.UserID, FromAt: from, ToAt: to})
	if err != nil {
		return Overview{}, err
	}
	for _, r := range eng {
		d := day(r.Day)
		if d == nil {
			continue
		}
		switch r.Kind {
		case "like":
			d.Likes = r.N
		case "comment":
			d.Comments = r.N
		case "follow":
			d.Follows = r.N
		}
	}
	src, err := s.q.ViewSources(ctx, store.ViewSourcesParams{CreatorID: p.UserID, FromAt: from, ToAt: to})
	if err != nil {
		return Overview{}, err
	}
	out.Sources = make([]SourceViews, len(src))
	for i, r := range src {
		out.Sources[i] = SourceViews{r.Source, r.N}
	}
	top, err := s.q.TopVideos(ctx, store.TopVideosParams{CreatorID: p.UserID, FromAt: from, ToAt: to, RowLimit: TopShown})
	if err != nil {
		return Overview{}, err
	}
	out.TopVideos = make([]TopVideo, len(top))
	for i, r := range top {
		out.TopVideos[i] = TopVideo{r.VideoID, r.Views, r.AvgWatchMs}
	}
	return out, nil
}

type payload struct {
	FollowerID uuid.UUID `json:"follower_id"`
	FolloweeID uuid.UUID `json:"followee_id"`
	UserID     uuid.UUID `json:"user_id"`
	AuthorID   uuid.UUID `json:"author_id"`
	VideoID    uuid.UUID `json:"video_id"`
	CreatorID  uuid.UUID `json:"creator_id"`
}

func (s *service) Handle(ctx context.Context, id uuid.UUID, subject string, body []byte) error {
	var p payload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil // malformed events are skipped, not retried forever
	}
	arg := store.RecordEngagementParams{EventID: id}
	var actor uuid.UUID
	switch subject {
	case events.SubjectVideoLiked:
		arg.CreatorID, arg.Kind, arg.VideoID, actor = p.CreatorID, "like", uuid.NullUUID{UUID: p.VideoID, Valid: true}, p.UserID
	case events.SubjectCommentCreated:
		arg.CreatorID, arg.Kind, arg.VideoID, actor = p.CreatorID, "comment", uuid.NullUUID{UUID: p.VideoID, Valid: true}, p.AuthorID
	case events.SubjectUserFollowed:
		arg.CreatorID, arg.Kind, actor = p.FolloweeID, "follow", p.FollowerID
	default:
		return nil
	}
	// Creators' own likes and comments on their videos are not counted.
	if arg.CreatorID == uuid.Nil || actor == arg.CreatorID {
		return nil
	}
	return s.q.RecordEngagement(ctx, arg)
}

func (s *service) Purge(ctx context.Context, now time.Time) (int64, error) {
	before := now.Add(-Retention)
	a, err := s.q.PurgeViewsBefore(ctx, before)
	if err != nil {
		return 0, err
	}
	b, err := s.q.PurgeProfileViewsBefore(ctx, before)
	return a + b, err
}

func (s *service) ViewCounts(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]int64, error) {
	if _, err := authz.RequireRole(ctx, authz.RoleModerator); err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]int64, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.ViewsByVideo(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.VideoID] = r.Views
	}
	return out, nil
}

func (s *service) ViewStatsAsOf(ctx context.Context, ids []uuid.UUID, asOf time.Time) (map[uuid.UUID]ViewStats, error) {
	out := make(map[uuid.UUID]ViewStats, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.ViewStatsAsOf(ctx, store.ViewStatsAsOfParams{VideoIds: ids, AsOf: asOf})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.VideoID] = ViewStats{Views: r.Views, WatchedMS: r.WatchedMs}
	}
	return out, nil
}

func (s *service) SeenBy(ctx context.Context, viewer uuid.UUID, since, asOf time.Time) ([]uuid.UUID, error) {
	return s.q.SeenBy(ctx, store.SeenByParams{ViewerID: viewer, SinceAt: since, AsOf: asOf})
}
