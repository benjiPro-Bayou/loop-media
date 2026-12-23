package content

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/content/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Who can watch a video (ADR 0045).
const (
	AudienceEveryone = "everyone"
	AudienceFriends  = "friends" // the creator and people they follow back
	AudienceOnlyMe   = "only_me"
)

// StateScheduled is a processed video waiting for its publish time.
const StateScheduled State = "scheduled"

// Post option limits (ADR 0045).
const (
	MaxLocationRunes = 60
	MinScheduleAhead = 15 * time.Minute
	MaxScheduleAhead = 30 * 24 * time.Hour
)

// Options are a video's post options.
type Options struct {
	Audience      string
	AllowComments bool
	AllowDuet     bool
	Location      string
	// CoverMS is the frame the worker uses for the thumbnail; nil = 1 s.
	CoverMS *int32
	// PublishAt delays publishing; nil publishes once processed.
	PublishAt *time.Time
}

// DefaultOptions are the options of a video uploaded without any.
func DefaultOptions() Options {
	return Options{Audience: AudienceEveryone, AllowComments: true, AllowDuet: true}
}

// OptionsPatch changes some options of an existing video. Nil fields stay.
type OptionsPatch struct {
	Audience      *string
	AllowComments *bool
	AllowDuet     *bool
	Location      *string
	// Caption replaces the caption (ADR 0062).
	Caption *string
}

// FriendsFunc says whether a and b follow each other.
type FriendsFunc func(ctx context.Context, a, b uuid.UUID) (bool, error)

func validAudience(a string) bool {
	return a == AudienceEveryone || a == AudienceFriends || a == AudienceOnlyMe
}

func cleanLocation(l string) (string, error) {
	l = strings.Join(strings.Fields(l), " ")
	if utf8.RuneCountInString(l) > MaxLocationRunes {
		return "", httpx.Validation("", httpx.FieldError{Field: "location", Message: "must be at most 60 characters"})
	}
	return l, nil
}

// clean checks options for a new upload.
func (o Options) clean(now time.Time) (Options, error) {
	if o.Audience == "" {
		o.Audience = AudienceEveryone
	}
	if !validAudience(o.Audience) {
		return o, httpx.Validation("", httpx.FieldError{Field: "audience", Message: "must be everyone, friends or only_me"})
	}
	loc, err := cleanLocation(o.Location)
	if err != nil {
		return o, err
	}
	o.Location = loc
	if o.CoverMS != nil && *o.CoverMS < 0 {
		return o, httpx.Validation("", httpx.FieldError{Field: "cover_ms", Message: "must not be negative"})
	}
	if o.PublishAt != nil {
		at := o.PublishAt.UTC().Truncate(time.Second)
		if at.Before(now.Add(MinScheduleAhead)) || at.After(now.Add(MaxScheduleAhead)) {
			return o, httpx.Unprocessable("schedule-out-of-range", "Publish time out of range",
				"a scheduled post must be between 15 minutes and 30 days ahead")
		}
		o.PublishAt = &at
	}
	return o, nil
}

func optionsOf(v store.ContentVideo) Options {
	o := Options{Audience: v.Audience, AllowComments: v.AllowComments, AllowDuet: v.AllowDuet,
		Location: v.Location, PublishAt: v.PublishAt}
	if v.CoverMs.Valid {
		c := v.CoverMs.Int32
		o.CoverMS = &c
	}
	return o
}

// mayWatch applies a private account and the audience of a published
// video to a viewer who is not its creator.
func (s *service) mayWatch(ctx context.Context, v store.ContentVideo, viewer uuid.UUID) (bool, error) {
	if s.cfg.Hidden != nil {
		if hidden, err := s.cfg.Hidden(ctx, viewer, []uuid.UUID{v.CreatorID}); err != nil || len(hidden) > 0 {
			return false, err
		}
	}
	switch v.Audience {
	case AudienceEveryone:
		return true, nil
	case AudienceFriends:
		if s.cfg.Friends == nil {
			return false, nil
		}
		return s.cfg.Friends(ctx, v.CreatorID, viewer)
	}
	return false, nil
}

// UpdateOptions changes the post options of the caller's own video. A
// published video's new audience or caption reaches search at once (video.published
// again: search drops videos not for everyone).
func (s *service) UpdateOptions(ctx context.Context, id uuid.UUID, in OptionsPatch) (Video, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Video{}, err
	}
	if in.Audience != nil && !validAudience(*in.Audience) {
		return Video{}, httpx.Validation("", httpx.FieldError{Field: "audience", Message: "must be everyone, friends or only_me"})
	}
	if in.Location != nil {
		l, err := cleanLocation(*in.Location)
		if err != nil {
			return Video{}, err
		}
		in.Location = &l
	}
	var verdict rules.Verdict
	if in.Caption != nil && strings.TrimSpace(*in.Caption) != "" {
		if err := authz.RequireNotRestricted(ctx); err != nil {
			return Video{}, err
		}
		if verdict, err = s.cfg.Filter.Screen(ctx, rules.SurfaceCaption, p.UserID, *in.Caption); err != nil {
			return Video{}, err
		}
	}
	var out Video
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		cur, err := q.GetVideoForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (cur.CreatorID != p.UserID || cur.State == store.ContentVideoStateRemoved)) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		arg := store.UpdatePostOptionsParams{ID: id, Audience: in.Audience, Location: in.Location, Caption: in.Caption}
		if in.AllowComments != nil {
			arg.AllowComments = pgtype.Bool{Bool: *in.AllowComments, Valid: true}
		}
		if in.AllowDuet != nil {
			arg.AllowDuet = pgtype.Bool{Bool: *in.AllowDuet, Valid: true}
		}
		v, err := q.UpdatePostOptions(ctx, arg)
		if err != nil {
			return err
		}
		if v.State == store.ContentVideoStatePublished && (v.Audience != cur.Audience || v.Caption != cur.Caption) {
			e := publishedEvent(v)
			e.Payload.(map[string]any)["update"] = true // not a new post: no mentions again
			if _, err := events.Write(ctx, tx, e); err != nil {
				return err
			}
		}
		out = toVideo(v)
		return s.cfg.Filter.Review(ctx, tx, verdict, p.UserID, rules.Target{Type: "video", ID: id})
	})
	return out, err
}

// PublishDue publishes scheduled videos whose time has come and writes
// video.published for each. core-api runs it every minute; it returns how many it published.
func PublishDue(ctx context.Context, pool *pgxpool.Pool, now time.Time) (int, error) {
	n := 0
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		rows, err := store.New(tx).PublishDue(ctx, &now)
		if err != nil {
			return err
		}
		for _, v := range rows {
			if _, err := events.Write(ctx, tx, publishedEvent(v)); err != nil {
				return err
			}
		}
		n = len(rows)
		return nil
	})
	return n, err
}
