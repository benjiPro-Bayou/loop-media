// Package content owns videos: uploads, states and publishing. Other
// modules use Service, never the content schema.
package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/storage"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// State is a video's lifecycle state.
type State string

// Video states.
const (
	StateAwaitingUpload State = "awaiting_upload"
	StateUploaded       State = "uploaded"
	StateInReview       State = "in_review" // new-account hold
	StatePublished      State = "published"
	StateRemoved        State = "removed"
)

// AllowedContentTypes are the upload types accepted: videos, photo posts
// (JPEG, PNG) and text posts (UTF-8 text; ADR 0046).
var AllowedContentTypes = map[string]bool{"video/mp4": true, "video/quicktime": true, "video/webm": true,
	"image/jpeg": true, "image/png": true, "text/plain": true}

// Size limits of photo and text posts (ADR 0046).
const (
	MaxPhotoBytes = 20 << 20
	MaxTextBytes  = 4 << 10
)

// Video is the public view of a video.
type Video struct {
	ID          uuid.UUID
	CreatorID   uuid.UUID
	State       State
	Caption     string
	CreatedAt   time.Time
	PublishedAt *time.Time
	// Media is set once the media pipeline has transcoded the video.
	Media *Media
	// RejectReason says why the pipeline refused it (state rejected).
	RejectReason string
	// SoundID is the sound the video uses (ADR 0041); nil until its own
	// original sound exists or when it has no audio.
	SoundID *uuid.UUID
	// Options are the post options (ADR 0045).
	Options Options
	// Remix is set on a Duet or Stitch (ADR 0047).
	Remix *RemixRef
}

// Media locates a transcoded video in the media bucket.
type Media struct {
	Prefix     string // folder holding master.m3u8 and thumb.jpg
	DurationMS int32
	Width      int32
	Height     int32
}

// UploadTicket is returned when an upload starts.
type UploadTicket struct {
	VideoID         uuid.UUID
	UploadURL       string
	RequiredHeaders map[string]string
	ExpiresAt       time.Time
}

// StartUpload is the input to Service.StartUpload.
type StartUpload struct {
	ContentType string
	SizeBytes   int64
	Caption     string
	// Look is the camera look as JSON (ADR 0039), already validated
	// against the API schema; nil means none. The media worker reads it.
	Look []byte
	// SoundID picks a listed sound for the video's audio (ADR 0041); the
	// media worker swaps it in. Nil keeps the recorded audio.
	SoundID *uuid.UUID
	// Edit is the Edit screen's changes as JSON (ADR 0046), already
	// validated against the API schema; nil means none.
	Edit []byte
	// Options are the post options (ADR 0045); nil means
	// DefaultOptions.
	Options *Options
	// Remix makes the upload a Duet or Stitch of another video (ADR
	// 0047); nil means none.
	Remix *Remix
}

// Service is the content module's public interface.
type Service interface {
	Discover
	StartUpload(ctx context.Context, in StartUpload) (UploadTicket, error)
	CompleteUpload(ctx context.Context, id uuid.UUID) (Video, error)
	// Get returns a video the caller may see: published, or their own;
	// moderators also see held (in_review) videos.
	Get(ctx context.Context, id uuid.UUID) (Video, error)
	ListPublished(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Video], error)
	// RankPool returns up to max videos published for everyone in
	// (since, asOf], newest first: the For You feed's candidates
	// (ADR 0056).
	RankPool(ctx context.Context, since, asOf time.Time, max int) ([]Video, error)
	// ListByCreator returns a creator's published videos, newest first;
	// the creator also sees their own unpublished ones.
	ListByCreator(ctx context.Context, creatorID uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Video], error)
	// Remove takes a video down after a moderation decision. Moderators
	// only; the moderation module calls it inside its own checks.
	Remove(ctx context.Context, id uuid.UUID) (Video, error)
	// Restore puts a removed video back (it must have been transcoded).
	// Moderators only; the moderation module calls it inside its checks.
	Restore(ctx context.Context, id uuid.UUID) (Video, error)
	// Release publishes a video held by the new-account hold (in_review).
	// Moderators only; the moderation module calls it when a review
	// report is closed with no violation. Any other state is left as is.
	Release(ctx context.Context, id uuid.UUID) (Video, error)
	// AdminList is the staff content list in any state, newest first.
	// Moderators only (ADR 0022).
	AdminList(ctx context.Context, f AdminFilter, after *httpx.Cursor, limit int) (httpx.Page[Video], error)
	// CountByCreator counts a creator's videos, all and published.
	// Moderators only.
	CountByCreator(ctx context.Context, creatorID uuid.UUID) (total, published int64, err error)
	// UpdateOptions changes the post options of the caller's own video.
	UpdateOptions(ctx context.Context, id uuid.UUID, in OptionsPatch) (Video, error)
	// Delete takes the caller's own video down for good (ADR 0062).
	Delete(ctx context.Context, id uuid.UUID) error
	// Watchable returns those of the videos the caller may watch, in the
	// order given (liked and saved lists).
	Watchable(ctx context.Context, ids []uuid.UUID) ([]Video, error)
	// ListFrom lists the creators' published videos, newest first: those
	// for everyone, and of friends also those for friends (ADR 0065).
	ListFrom(ctx context.Context, creators, friends []uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Video], error)
	// Visible leaves out videos of private accounts the caller does not
	// follow, for lists shared between viewers (RankPool).
	Visible(ctx context.Context, vs []Video) ([]Video, error)
}

// AdminFilter narrows AdminList. Empty fields match everything.
type AdminFilter struct {
	State     State
	Query     string // video ID, or part of the caption
	CreatorID uuid.UUID
}

// MaxUploadBytes is the platform ceiling on a video upload (2 GiB), the
// maximum in the contract. Config.MaxBytes may only lower it.
const MaxUploadBytes = 2 << 30

// Config holds upload limits.
type Config struct {
	Bucket   string
	MaxBytes int64 // per-environment limit, at most MaxUploadBytes
	URLTTL   time.Duration
	// Filter screens captions (ADR 0024); nil means no screening.
	Filter rules.Filter
	// Friends says whether two users follow each other, for videos shared
	// with friends (ADR 0045); nil shows them to their creator only.
	Friends FriendsFunc
	// Settings reads a creator's privacy settings, for who may Duet or
	// Stitch their videos (ADR 0047); nil allows everyone.
	Settings users.SettingsFunc
	// Blocked refuses remixes between users who block each other; nil
	// checks nothing.
	Blocked BlockedFunc
	// Hidden says which creators' videos a viewer may not see (private
	// accounts, ADR 0063); nil hides none.
	Hidden HiddenFunc
}

// New returns the PostgreSQL-backed service.
func New(pool *pgxpool.Pool, objects storage.ObjectStore, cfg Config) Service {
	if cfg.Filter == nil {
		cfg.Filter = rules.None{}
	}
	return &service{pool: pool, q: store.New(pool), objects: objects, cfg: cfg}
}

type service struct {
	pool    *pgxpool.Pool
	q       *store.Queries
	objects storage.ObjectStore
	cfg     Config
}

func toVideo(v store.ContentVideo) Video {
	out := Video{ID: v.ID, CreatorID: v.CreatorID, State: State(v.State), Caption: v.Caption,
		CreatedAt: v.CreatedAt, PublishedAt: v.PublishedAt, Options: optionsOf(v), Remix: remixRef(v)}
	if v.MediaPrefix != nil {
		out.Media = &Media{Prefix: *v.MediaPrefix, DurationMS: v.DurationMs.Int32, Width: v.Width.Int32, Height: v.Height.Int32}
	}
	if v.RejectReason != nil {
		out.RejectReason = *v.RejectReason
	}
	if v.SoundID.Valid {
		id := v.SoundID.UUID
		out.SoundID = &id
	}
	return out
}

func (s *service) StartUpload(ctx context.Context, in StartUpload) (UploadTicket, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return UploadTicket{}, err
	}
	if err := authz.RequireNotRestricted(ctx); err != nil {
		return UploadTicket{}, err
	}
	if !AllowedContentTypes[in.ContentType] {
		return UploadTicket{}, httpx.Validation("", httpx.FieldError{Field: "content_type", Message: "is not an accepted video type"})
	}
	if in.SizeBytes < 1 || in.SizeBytes > MaxUploadBytes {
		return UploadTicket{}, httpx.Validation("", httpx.FieldError{Field: "size_bytes", Message: "is outside the allowed size"})
	}
	if (strings.HasPrefix(in.ContentType, "image/") && in.SizeBytes > MaxPhotoBytes) || (in.ContentType == "text/plain" && in.SizeBytes > MaxTextBytes) {
		return UploadTicket{}, httpx.Unprocessable("upload-too-large", "Upload too large", "photos may be up to 20 MB and text posts up to 4 KB")
	}
	if in.SizeBytes > s.cfg.MaxBytes {
		return UploadTicket{}, httpx.Unprocessable("upload-too-large", "Upload too large",
			fmt.Sprintf("this environment accepts videos up to %d bytes", s.cfg.MaxBytes))
	}
	var verdict rules.Verdict
	if strings.TrimSpace(in.Caption) != "" {
		if verdict, err = s.cfg.Filter.Screen(ctx, rules.SurfaceCaption, p.UserID, in.Caption); err != nil {
			return UploadTicket{}, err
		}
	}
	var sound uuid.NullUUID
	if in.SoundID != nil {
		if _, err := s.Sound(ctx, *in.SoundID); err != nil {
			if pr := (*httpx.Problem)(nil); errors.As(err, &pr) && pr.Status == 404 {
				return UploadTicket{}, httpx.Unprocessable("sound-unavailable", "Sound unavailable", "the sound does not exist or its video is no longer published")
			}
			return UploadTicket{}, err
		}
		sound = uuid.NullUUID{UUID: *in.SoundID, Valid: true}
	}
	opts := DefaultOptions()
	if in.Options != nil {
		opts = *in.Options
	}
	opts, err = opts.clean(time.Now())
	if err != nil {
		return UploadTicket{}, err
	}
	var remixOf uuid.NullUUID
	var remix []byte
	if in.Remix != nil {
		if !strings.HasPrefix(in.ContentType, "video/") {
			return UploadTicket{}, httpx.Validation("", httpx.FieldError{Field: "remix", Message: "needs a video upload"})
		}
		r, b, err := s.checkRemix(ctx, p.UserID, *in.Remix)
		if err != nil {
			return UploadTicket{}, err
		}
		remixOf, remix = uuid.NullUUID{UUID: r.Of, Valid: true}, b
	}
	var cover pgtype.Int4
	if opts.CoverMS != nil {
		cover = pgtype.Int4{Int32: *opts.CoverMS, Valid: true}
	}
	id := uuid.New()
	key := "videos/" + id.String() + "/original"
	put, err := s.objects.PresignPut(ctx, s.cfg.Bucket, key, in.ContentType, in.SizeBytes, s.cfg.URLTTL)
	if err != nil {
		return UploadTicket{}, err
	}
	if _, err := s.q.InsertVideo(ctx, store.InsertVideoParams{
		ID: id, CreatorID: p.UserID, Caption: in.Caption, ContentType: in.ContentType,
		SizeBytes: in.SizeBytes, ObjectKey: key, Look: in.Look, SoundID: sound,
		Audience: opts.Audience, AllowComments: opts.AllowComments, AllowDuet: opts.AllowDuet,
		Location: opts.Location, CoverMs: cover, PublishAt: opts.PublishAt, Edit: in.Edit,
		RemixOf: remixOf, Remix: remix,
	}); err != nil {
		return UploadTicket{}, err
	}
	if err := s.cfg.Filter.Review(ctx, s.pool, verdict, p.UserID, rules.Target{Type: "video", ID: id}); err != nil {
		return UploadTicket{}, err
	}
	return UploadTicket{VideoID: id, UploadURL: put.URL, RequiredHeaders: put.RequiredHeaders, ExpiresAt: put.ExpiresAt}, nil
}

func (s *service) CompleteUpload(ctx context.Context, id uuid.UUID) (Video, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Video{}, err
	}
	var out Video
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		v, err := q.GetVideoForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && v.CreatorID != p.UserID) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if v.State != store.ContentVideoStateAwaitingUpload {
			if v.State == store.ContentVideoStateUploaded {
				out = toVideo(v) // repeated call: no second event
				return nil
			}
			return httpx.Conflict("the upload is already being processed")
		}
		size, err := s.objects.Size(ctx, s.cfg.Bucket, v.ObjectKey)
		if errors.Is(err, storage.ErrNotFound) {
			return httpx.Conflict("the file has not been uploaded yet")
		}
		if err != nil {
			return err
		}
		if size != v.SizeBytes {
			return httpx.Conflict("the uploaded file size does not match the declared size")
		}
		v, err = q.MarkUploaded(ctx, id)
		if err != nil {
			return err
		}
		payload := map[string]any{
			"video_id": v.ID, "creator_id": v.CreatorID, "object_key": v.ObjectKey, "content_type": v.ContentType,
			"media_token": v.MediaToken,
		}
		if len(v.Look) > 0 {
			payload["look"] = json.RawMessage(v.Look)
		}
		if v.CoverMs.Valid {
			payload["cover_ms"] = v.CoverMs.Int32 // thumbnail frame
		}
		if len(v.Edit) > 0 {
			payload["edit"] = json.RawMessage(v.Edit)
		}
		if rm, err := remixPayload(ctx, q, v); err != nil {
			return err
		} else if rm != nil {
			payload["remix"] = rm // Duet or Stitch (ADR 0047)
		}
		if v.SoundID.Valid {
			// The worker replaces the recorded audio with this file.
			snd, err := q.GetSoundByID(ctx, v.SoundID.UUID)
			if err != nil {
				return err
			}
			payload["sound"] = map[string]any{"id": snd.ID, "audio_key": snd.AudioKey}
		}
		if _, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectVideoUploaded, Payload: payload}); err != nil {
			return err
		}
		out = toVideo(v)
		return nil
	})
	return out, err
}

func (s *service) Get(ctx context.Context, id uuid.UUID) (Video, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Video{}, err
	}
	v, err := s.q.GetVideo(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Video{}, httpx.NotFound("")
	}
	if err != nil {
		return Video{}, err
	}
	if v.DeletedAt != nil {
		return Video{}, httpx.NotFound("")
	}
	// Moderators also see held videos, to review them.
	held := v.State == store.ContentVideoStateInReview && p.HasRole(authz.RoleModerator)
	if v.State != store.ContentVideoStatePublished && v.CreatorID != p.UserID && !held {
		return Video{}, httpx.NotFound("")
	}
	if v.State == store.ContentVideoStatePublished && v.CreatorID != p.UserID && !p.HasRole(authz.RoleModerator) {
		ok, err := s.mayWatch(ctx, v, p.UserID)
		if err != nil {
			return Video{}, err
		}
		if !ok {
			return Video{}, httpx.NotFound("")
		}
	}
	return toVideo(v), nil
}

func (s *service) ListPublished(ctx context.Context, after *httpx.Cursor, limit int) (httpx.Page[Video], error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return httpx.Page[Video]{}, err
	}
	arg := store.ListPublishedParams{RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListPublished(ctx, arg)
	if err != nil {
		return httpx.Page[Video]{}, err
	}
	vs := make([]Video, len(rows))
	for i, r := range rows {
		vs[i] = toVideo(r)
	}
	page := httpx.BuildPage(vs, limit, func(v Video) httpx.Cursor { return httpx.Cursor{At: *v.PublishedAt, ID: v.ID} })
	page.Items, err = s.Visible(ctx, page.Items)
	return page, err
}

func (s *service) ListFrom(ctx context.Context, creators, friends []uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Video], error) {
	if _, err := authz.FromContext(ctx); err != nil || len(creators) == 0 {
		return httpx.Page[Video]{}, err
	}
	at, aid := cursorArgs(after)
	rows, err := s.q.ListFrom(ctx, store.ListFromParams{Creators: creators, Friends: friends, AfterAt: at, AfterID: aid, RowLimit: httpx.RowLimit(limit)})
	if err != nil {
		return httpx.Page[Video]{}, err
	}
	vs := make([]Video, len(rows))
	for i, r := range rows {
		vs[i] = toVideo(r)
	}
	return httpx.BuildPage(vs, limit, func(v Video) httpx.Cursor { return httpx.Cursor{At: *v.PublishedAt, ID: v.ID} }), nil
}

func (s *service) RankPool(ctx context.Context, since, asOf time.Time, max int) ([]Video, error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return nil, err
	}
	rows, err := s.q.RankPool(ctx, store.RankPoolParams{SinceAt: since, AsOf: asOf, RowLimit: int32(min(max, 5000))}) // #nosec G115 -- capped
	if err != nil {
		return nil, err
	}
	out := make([]Video, len(rows))
	for i, r := range rows {
		out[i] = toVideo(r)
	}
	return out, nil
}

func (s *service) ListByCreator(ctx context.Context, creatorID uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Video], error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return httpx.Page[Video]{}, err
	}
	arg := store.ListByCreatorParams{CreatorID: creatorID, IncludeOwn: p.UserID == creatorID, RowLimit: httpx.RowLimit(limit)}
	if !arg.IncludeOwn && s.cfg.Friends != nil {
		if arg.Friend, err = s.cfg.Friends(ctx, creatorID, p.UserID); err != nil {
			return httpx.Page[Video]{}, err
		}
	}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListByCreator(ctx, arg)
	if err != nil {
		return httpx.Page[Video]{}, err
	}
	vs := make([]Video, len(rows))
	for i, r := range rows {
		vs[i] = toVideo(r)
	}
	return httpx.BuildPage(vs, limit, func(v Video) httpx.Cursor { return httpx.Cursor{At: v.CreatedAt, ID: v.ID} }), nil
}

func (s *service) Remove(ctx context.Context, id uuid.UUID) (Video, error) {
	if _, err := authz.RequireRole(ctx, authz.RoleModerator); err != nil {
		return Video{}, err
	}
	var v store.ContentVideo
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if v, err = s.q.WithTx(tx).RemoveVideo(ctx, id); err != nil {
			return err
		}
		_, err = events.Write(ctx, tx, events.Event{Subject: events.SubjectVideoRemoved, Payload: map[string]any{"video_id": id}})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Already removed, or no such video.
		cur, gerr := s.q.GetVideo(ctx, id)
		if gerr != nil {
			return Video{}, httpx.NotFound("")
		}
		return toVideo(cur), nil
	}
	if err != nil {
		return Video{}, err
	}
	return toVideo(v), nil
}

// Publish marks a video published and writes video.published in the same
// transaction, so search and feeds learn of it. It has no authorization
// check: it is for the media pipeline (after scanning and transcoding) and
// tests, never for a request handler.
func Publish(ctx context.Context, pool *pgxpool.Pool, id uuid.UUID, at time.Time) error {
	return db.InTx(ctx, pool, func(tx pgx.Tx) error {
		v, err := store.New(tx).PublishVideo(ctx, store.PublishVideoParams{ID: id, PublishedAt: &at})
		if err != nil {
			return err
		}
		_, err = events.Write(ctx, tx, publishedEvent(v))
		return err
	})
}

// HoldPublished takes a published video out of view (state in_review)
// inside tx and writes video.held, for automated moderation (ADR 0057).
// It reports whether the video was held; another state changes nothing.
// No authorization check: event consumers only.
func HoldPublished(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Video, bool, error) {
	v, err := store.New(tx).HoldPublished(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Video{}, false, nil
	}
	if err != nil {
		return Video{}, false, err
	}
	_, err = events.Write(ctx, tx, events.Event{Subject: events.SubjectVideoHeld, Payload: map[string]any{"video_id": v.ID, "creator_id": v.CreatorID}})
	return toVideo(v), err == nil, err
}

func publishedEvent(v store.ContentVideo) events.Event {
	p := map[string]any{"video_id": v.ID, "creator_id": v.CreatorID, "caption": v.Caption, "audience": v.Audience}
	if v.PublishedAt != nil {
		p["published_at"] = v.PublishedAt.UTC()
	}
	return events.Event{Subject: events.SubjectVideoPublished, Payload: p}
}

// ReplayPublished writes video.published again for every published video,
// in batches, so a new or rebuilt search index catches up. Consumers are
// idempotent. It returns how many events it wrote.
func ReplayPublished(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	n, after := 0, uuid.Nil
	for {
		var rows []store.ContentVideo
		err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
			var err error
			if rows, err = store.New(tx).ListPublishedAfter(ctx, store.ListPublishedAfterParams{After: after, Lim: replayBatch}); err != nil {
				return err
			}
			for _, v := range rows {
				if _, err := events.Write(ctx, tx, publishedEvent(v)); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil || len(rows) == 0 {
			return n, err
		}
		n += len(rows)
		after = rows[len(rows)-1].ID
	}
}

const replayBatch = 500

func (s *service) Restore(ctx context.Context, id uuid.UUID) (Video, error) {
	if _, err := authz.RequireRole(ctx, authz.RoleModerator); err != nil {
		return Video{}, err
	}
	var v store.ContentVideo
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if v, err = s.q.WithTx(tx).RestoreVideo(ctx, id); err != nil {
			return err
		}
		// media-worker puts the served files back.
		if _, err = events.Write(ctx, tx, events.Event{Subject: events.SubjectVideoRestored, Payload: map[string]any{"video_id": id}}); err != nil {
			return err
		}
		_, err = events.Write(ctx, tx, publishedEvent(v))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		cur, gerr := s.q.GetVideo(ctx, id)
		if gerr != nil {
			return Video{}, httpx.NotFound("")
		}
		if cur.State == store.ContentVideoState(StatePublished) {
			return toVideo(cur), nil // already up
		}
		return Video{}, httpx.Conflict("only a removed video that was processed can be restored")
	}
	if err != nil {
		return Video{}, err
	}
	return toVideo(v), nil
}

func (s *service) Release(ctx context.Context, id uuid.UUID) (Video, error) {
	if _, err := authz.RequireRole(ctx, authz.RoleModerator); err != nil {
		return Video{}, err
	}
	var v store.ContentVideo
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if v, err = s.q.WithTx(tx).ReleaseVideo(ctx, id); err != nil {
			return err
		}
		if v.State != store.ContentVideoStatePublished {
			return nil // scheduled: PublishDue publishes it
		}
		_, err = events.Write(ctx, tx, publishedEvent(v))
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		cur, gerr := s.q.GetVideo(ctx, id)
		if gerr != nil {
			return Video{}, httpx.NotFound("")
		}
		return toVideo(cur), nil
	}
	if err != nil {
		return Video{}, err
	}
	return toVideo(v), nil
}

func (s *service) AdminList(ctx context.Context, f AdminFilter, after *httpx.Cursor, limit int) (httpx.Page[Video], error) {
	if _, err := authz.RequireRole(ctx, authz.RoleModerator); err != nil {
		return httpx.Page[Video]{}, err
	}
	q := strings.TrimSpace(f.Query)
	if utf8.RuneCountInString(q) > 100 {
		return httpx.Page[Video]{}, httpx.Validation("", httpx.FieldError{Field: "q", Message: "must be at most 100 characters"})
	}
	arg := store.AdminListVideosParams{Q: strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q), RowLimit: httpx.RowLimit(limit)}
	if f.State != "" {
		arg.State = store.NullContentVideoState{ContentVideoState: store.ContentVideoState(f.State), Valid: true}
	}
	if f.CreatorID != uuid.Nil {
		arg.CreatorID = uuid.NullUUID{UUID: f.CreatorID, Valid: true}
	}
	if after != nil {
		arg.AfterAt = &after.At
		arg.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.AdminListVideos(ctx, arg)
	if err != nil {
		return httpx.Page[Video]{}, err
	}
	vs := make([]Video, len(rows))
	for i, r := range rows {
		vs[i] = toVideo(r)
	}
	return httpx.BuildPage(vs, limit, func(v Video) httpx.Cursor { return httpx.Cursor{At: v.CreatedAt, ID: v.ID} }), nil
}

func (s *service) CountByCreator(ctx context.Context, creatorID uuid.UUID) (int64, int64, error) {
	if _, err := authz.RequireRole(ctx, authz.RoleModerator); err != nil {
		return 0, 0, err
	}
	c, err := s.q.CountByCreator(ctx, creatorID)
	return c.Total, c.Published, err
}
