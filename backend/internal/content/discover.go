package content

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/content/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Sound is an original sound: the audio of a published video, which other
// videos may use (ADR 0041).
type Sound struct {
	ID            uuid.UUID
	OwnerID       uuid.UUID
	SourceVideoID uuid.UUID
	Title         string
	DurationMS    int32
	// AudioKey is the media bucket key of the extracted AAC audio.
	AudioKey   string
	VideoCount int64
	CreatedAt  time.Time
}

// Playlist is a named group of a creator's own published videos.
type Playlist struct {
	ID         uuid.UUID
	OwnerID    uuid.UUID
	Name       string
	VideoCount int64
	CreatedAt  time.Time
}

// Playlist limits.
const (
	MaxPlaylists         = 50
	MaxPlaylistVideos    = 500
	MaxPlaylistNameRunes = 40
	// TrendWindow is how far back trends look.
	TrendWindow = 7 * 24 * time.Hour
)

// Discover is the part of the content module behind sounds, trends and
// playlists (ADR 0041). service implements it; Service embeds it.
type Discover interface {
	// Sound returns a listed sound (its source video is published).
	Sound(ctx context.Context, id uuid.UUID) (Sound, error)
	// SoundVideos lists published videos using a sound, newest first.
	SoundVideos(ctx context.Context, id uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Video], error)
	// SearchSounds finds listed sounds by title, newest first.
	SearchSounds(ctx context.Context, q string, after *httpx.Cursor, limit int) (httpx.Page[Sound], error)
	// TrendingSounds ranks sounds by videos published with them in the
	// last TrendWindow.
	TrendingSounds(ctx context.Context, now time.Time, limit int) ([]Sound, error)
	// Playlists lists a user's playlists, newest first.
	Playlists(ctx context.Context, owner uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Playlist], error)
	// Playlist returns any playlist.
	Playlist(ctx context.Context, id uuid.UUID) (Playlist, error)
	CreatePlaylist(ctx context.Context, name string) (Playlist, error)
	RenamePlaylist(ctx context.Context, id uuid.UUID, name string) (Playlist, error)
	DeletePlaylist(ctx context.Context, id uuid.UUID) error
	// PlaylistVideos lists a playlist's published videos, latest added first.
	PlaylistVideos(ctx context.Context, id uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Video], error)
	// AddToPlaylist adds one of the owner's own published videos.
	AddToPlaylist(ctx context.Context, id, videoID uuid.UUID) (Playlist, error)
	RemoveFromPlaylist(ctx context.Context, id, videoID uuid.UUID) (Playlist, error)
}

func cursorArgs(after *httpx.Cursor) (*time.Time, uuid.NullUUID) {
	if after == nil {
		return nil, uuid.NullUUID{}
	}
	return &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
}

// likeEscape makes q match literally inside ILIKE '%' || q || '%'.
func likeEscape(q string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
}

func soundOut(r store.ContentSound, count int64) Sound {
	return Sound{ID: r.ID, OwnerID: r.OwnerID, SourceVideoID: r.SourceVideoID, Title: r.Title,
		DurationMS: r.DurationMs, AudioKey: r.AudioKey, VideoCount: count, CreatedAt: r.CreatedAt}
}

func (s *service) Sound(ctx context.Context, id uuid.UUID) (Sound, error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return Sound{}, err
	}
	r, err := s.q.GetListedSound(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Sound{}, httpx.NotFound("")
	}
	if err != nil {
		return Sound{}, err
	}
	return soundOut(store.ContentSound{ID: r.ID, OwnerID: r.OwnerID, SourceVideoID: r.SourceVideoID, Title: r.Title,
		DurationMs: r.DurationMs, AudioKey: r.AudioKey, CreatedAt: r.CreatedAt}, r.VideoCount), nil
}

func (s *service) SoundVideos(ctx context.Context, id uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Video], error) {
	if _, err := s.Sound(ctx, id); err != nil {
		return httpx.Page[Video]{}, err
	}
	at, aid := cursorArgs(after)
	rows, err := s.q.ListBySound(ctx, store.ListBySoundParams{SoundID: uuid.NullUUID{UUID: id, Valid: true}, AfterAt: at, AfterID: aid, RowLimit: httpx.RowLimit(limit)})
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

func (s *service) SearchSounds(ctx context.Context, q string, after *httpx.Cursor, limit int) (httpx.Page[Sound], error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return httpx.Page[Sound]{}, err
	}
	q = strings.TrimSpace(q)
	if q == "" || utf8.RuneCountInString(q) > 100 {
		return httpx.Page[Sound]{}, httpx.Validation("", httpx.FieldError{Field: "q", Message: "must be 1 to 100 characters"})
	}
	at, aid := cursorArgs(after)
	rows, err := s.q.SearchSounds(ctx, store.SearchSoundsParams{Q: likeEscape(q), AfterAt: at, AfterID: aid, RowLimit: httpx.RowLimit(limit)})
	if err != nil {
		return httpx.Page[Sound]{}, err
	}
	out := make([]Sound, len(rows))
	for i, r := range rows {
		out[i] = soundOut(store.ContentSound{ID: r.ID, OwnerID: r.OwnerID, SourceVideoID: r.SourceVideoID, Title: r.Title,
			DurationMs: r.DurationMs, AudioKey: r.AudioKey, CreatedAt: r.CreatedAt}, r.VideoCount)
	}
	return httpx.BuildPage(out, limit, func(x Sound) httpx.Cursor { return httpx.Cursor{At: x.CreatedAt, ID: x.ID} }), nil
}

func (s *service) TrendingSounds(ctx context.Context, now time.Time, limit int) ([]Sound, error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return nil, err
	}
	rows, err := s.q.TrendingSounds(ctx, store.TrendingSoundsParams{Since: now.Add(-TrendWindow), RowLimit: int32(min(max(limit, 1), 50))})
	if err != nil {
		return nil, err
	}
	out := make([]Sound, len(rows))
	for i, r := range rows {
		out[i] = soundOut(store.ContentSound{ID: r.ID, OwnerID: r.OwnerID, SourceVideoID: r.SourceVideoID, Title: r.Title,
			DurationMs: r.DurationMs, AudioKey: r.AudioKey, CreatedAt: r.CreatedAt}, r.VideoCount)
	}
	return out, nil
}

func playlistName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > MaxPlaylistNameRunes {
		return "", httpx.Validation("", httpx.FieldError{Field: "name", Message: "must be 1 to 40 characters"})
	}
	return name, nil
}

func (s *service) Playlists(ctx context.Context, owner uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Playlist], error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return httpx.Page[Playlist]{}, err
	}
	at, aid := cursorArgs(after)
	rows, err := s.q.ListPlaylists(ctx, store.ListPlaylistsParams{OwnerID: owner, AfterAt: at, AfterID: aid, RowLimit: httpx.RowLimit(limit)})
	if err != nil {
		return httpx.Page[Playlist]{}, err
	}
	out := make([]Playlist, len(rows))
	for i, r := range rows {
		out[i] = Playlist{ID: r.ID, OwnerID: r.OwnerID, Name: r.Name, VideoCount: r.VideoCount, CreatedAt: r.CreatedAt}
	}
	return httpx.BuildPage(out, limit, func(p Playlist) httpx.Cursor { return httpx.Cursor{At: p.CreatedAt, ID: p.ID} }), nil
}

// screenName runs a public name through the caption filter (ADR 0024).
func (s *service) screenName(ctx context.Context, user uuid.UUID, name string) error {
	// A block rule fails here (422); review rules are not filed for a
	// playlist name, which the owner can rename at any time.
	_, err := s.cfg.Filter.Screen(ctx, rules.SurfaceCaption, user, name)
	return err
}

func (s *service) CreatePlaylist(ctx context.Context, name string) (Playlist, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Playlist{}, err
	}
	if name, err = playlistName(name); err != nil {
		return Playlist{}, err
	}
	if err := s.screenName(ctx, p.UserID, name); err != nil {
		return Playlist{}, err
	}
	var out Playlist
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Serialise one owner's creates so the limit holds.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 41))", p.UserID.String()); err != nil {
			return err
		}
		n, err := q.CountPlaylists(ctx, p.UserID)
		if err != nil {
			return err
		}
		if n >= MaxPlaylists {
			return httpx.Unprocessable("playlist-limit", "Too many playlists", "a profile can have up to 50 playlists")
		}
		r, err := q.InsertPlaylist(ctx, store.InsertPlaylistParams{ID: uuid.New(), OwnerID: p.UserID, Name: name})
		out = Playlist{ID: r.ID, OwnerID: r.OwnerID, Name: r.Name, CreatedAt: r.CreatedAt}
		return err
	})
	return out, err
}

// ownPlaylist returns the caller's playlist, or 404 for anyone else's.
func (s *service) ownPlaylist(ctx context.Context, q *store.Queries, id uuid.UUID) (Playlist, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return Playlist{}, err
	}
	r, err := q.GetPlaylist(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && r.OwnerID != p.UserID) {
		return Playlist{}, httpx.NotFound("")
	}
	if err != nil {
		return Playlist{}, err
	}
	return Playlist{ID: r.ID, OwnerID: r.OwnerID, Name: r.Name, VideoCount: r.VideoCount, CreatedAt: r.CreatedAt}, nil
}

func (s *service) Playlist(ctx context.Context, id uuid.UUID) (Playlist, error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return Playlist{}, err
	}
	r, err := s.q.GetPlaylist(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Playlist{}, httpx.NotFound("")
	}
	if err != nil {
		return Playlist{}, err
	}
	return Playlist{ID: r.ID, OwnerID: r.OwnerID, Name: r.Name, VideoCount: r.VideoCount, CreatedAt: r.CreatedAt}, nil
}

func (s *service) RenamePlaylist(ctx context.Context, id uuid.UUID, name string) (Playlist, error) {
	pl, err := s.ownPlaylist(ctx, s.q, id)
	if err != nil {
		return Playlist{}, err
	}
	if name, err = playlistName(name); err != nil {
		return Playlist{}, err
	}
	if err := s.screenName(ctx, pl.OwnerID, name); err != nil {
		return Playlist{}, err
	}
	if _, err := s.q.RenamePlaylist(ctx, store.RenamePlaylistParams{ID: id, OwnerID: pl.OwnerID, Name: name}); err != nil {
		return Playlist{}, err
	}
	pl.Name = name
	return pl, nil
}

func (s *service) DeletePlaylist(ctx context.Context, id uuid.UUID) error {
	pl, err := s.ownPlaylist(ctx, s.q, id)
	if err != nil {
		return err
	}
	_, err = s.q.DeletePlaylist(ctx, store.DeletePlaylistParams{ID: id, OwnerID: pl.OwnerID})
	return err
}

func (s *service) PlaylistVideos(ctx context.Context, id uuid.UUID, after *httpx.Cursor, limit int) (httpx.Page[Video], error) {
	if _, err := authz.FromContext(ctx); err != nil {
		return httpx.Page[Video]{}, err
	}
	if _, err := s.q.GetPlaylist(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return httpx.Page[Video]{}, httpx.NotFound("")
	} else if err != nil {
		return httpx.Page[Video]{}, err
	}
	at, aid := cursorArgs(after)
	rows, err := s.q.ListPlaylistVideos(ctx, store.ListPlaylistVideosParams{PlaylistID: id, AfterAt: at, AfterID: aid, RowLimit: httpx.RowLimit(limit)})
	if err != nil {
		return httpx.Page[Video]{}, err
	}
	type item struct {
		v  Video
		at time.Time
	}
	items := make([]item, len(rows))
	for i, r := range rows {
		items[i] = item{v: toVideo(store.ContentVideo{ID: r.ID, CreatorID: r.CreatorID, State: r.State, Caption: r.Caption,
			ContentType: r.ContentType, SizeBytes: r.SizeBytes, ObjectKey: r.ObjectKey, CreatedAt: r.CreatedAt,
			UploadedAt: r.UploadedAt, PublishedAt: r.PublishedAt, MediaToken: r.MediaToken, MediaPrefix: r.MediaPrefix,
			DurationMs: r.DurationMs, Width: r.Width, Height: r.Height, RejectReason: r.RejectReason, Look: r.Look, SoundID: r.SoundID}), at: r.AddedAt}
	}
	page := httpx.BuildPage(items, limit, func(x item) httpx.Cursor { return httpx.Cursor{At: x.at, ID: x.v.ID} })
	out := httpx.Page[Video]{Items: make([]Video, len(page.Items)), NextCursor: page.NextCursor}
	for i, x := range page.Items {
		out.Items[i] = x.v
	}
	out.Items, err = s.Visible(ctx, out.Items)
	return out, err
}

func (s *service) AddToPlaylist(ctx context.Context, id, videoID uuid.UUID) (Playlist, error) {
	var out Playlist
	err := db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		pl, err := s.ownPlaylist(ctx, q, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1, 41))", id.String()); err != nil {
			return err
		}
		v, err := q.GetVideo(ctx, videoID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && v.CreatorID != pl.OwnerID) {
			return httpx.NotFound("")
		}
		if err != nil {
			return err
		}
		if v.State != store.ContentVideoStatePublished {
			return httpx.Unprocessable("video-not-published", "Video not published", "only published videos can go in a playlist")
		}
		n, err := q.CountPlaylistVideos(ctx, id)
		if err != nil {
			return err
		}
		if n >= MaxPlaylistVideos {
			return httpx.Unprocessable("playlist-full", "Playlist full", "a playlist holds up to 500 videos")
		}
		if err := q.AddPlaylistVideo(ctx, store.AddPlaylistVideoParams{PlaylistID: id, VideoID: videoID}); err != nil {
			return err
		}
		out, err = s.ownPlaylist(ctx, q, id)
		return err
	})
	return out, err
}

func (s *service) RemoveFromPlaylist(ctx context.Context, id, videoID uuid.UUID) (Playlist, error) {
	if _, err := s.ownPlaylist(ctx, s.q, id); err != nil {
		return Playlist{}, err
	}
	if err := s.q.RemovePlaylistVideo(ctx, store.RemovePlaylistVideoParams{PlaylistID: id, VideoID: videoID}); err != nil {
		return Playlist{}, err
	}
	return s.ownPlaylist(ctx, s.q, id)
}
