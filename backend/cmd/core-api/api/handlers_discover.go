package api

import (
	"context"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/images"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Discover, sounds and playlists (ADR 0041).

// trendSize is how many hashtags and sounds Discover shows.
const trendSize = 10

// photoURL is the public address of a profile photo; nil when there is none.
func (h *Handlers) photoURL(u users.User) *string {
	if u.Photo == nil || h.MediaBaseURL == "" {
		return nil
	}
	return new(h.MediaBaseURL + "/" + users.PhotoKey(u.ID, *u.Photo))
}

func (h *Handlers) userOut(u users.User) User {
	out := User{Id: u.ID, Handle: u.Handle, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt, Bio: &u.Bio, PhotoUrl: h.photoURL(u)}
	if u.Link != "" {
		out.Link = &u.Link
	}
	return out
}

func (h *Handlers) soundOut(s content.Sound) Sound {
	out := Sound{Id: s.ID, OwnerId: s.OwnerID, SourceVideoId: s.SourceVideoID, Title: s.Title,
		DurationMs: s.DurationMS, VideoCount: s.VideoCount, CreatedAt: s.CreatedAt}
	if h.MediaBaseURL != "" && s.AudioKey != "" {
		u := h.MediaBaseURL + "/" + s.AudioKey
		out.AudioUrl = &u
	}
	return out
}

func playlistOut(p content.Playlist) Playlist {
	return Playlist{Id: p.ID, OwnerId: p.OwnerID, Name: p.Name, VideoCount: p.VideoCount, CreatedAt: p.CreatedAt}
}

func (h *Handlers) videoPage(p httpx.Page[content.Video]) VideoPage {
	items := make([]Video, len(p.Items))
	for i, v := range p.Items {
		items[i] = h.videoOut(v)
	}
	return VideoPage{Items: items, NextCursor: p.NextCursor}
}

func (h *Handlers) UpdateCurrentUser(ctx context.Context, req UpdateCurrentUserRequestObject) (UpdateCurrentUserResponseObject, error) {
	u, err := h.S.Users.Update(ctx, users.ProfileUpdate{DisplayName: req.Body.DisplayName, Bio: req.Body.Bio, Link: req.Body.Link, Handle: req.Body.Handle})
	if err != nil {
		return nil, err
	}
	return UpdateCurrentUser200JSONResponse(h.userOut(u)), nil
}

func (h *Handlers) SetMyPhoto(ctx context.Context, req SetMyPhotoRequestObject) (SetMyPhotoResponseObject, error) {
	data, err := io.ReadAll(io.LimitReader(req.Body, images.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	u, err := h.S.Users.SetPhoto(ctx, data)
	if err != nil {
		return nil, err
	}
	return SetMyPhoto200JSONResponse(h.userOut(u)), nil
}

func (h *Handlers) RemoveMyPhoto(ctx context.Context, _ RemoveMyPhotoRequestObject) (RemoveMyPhotoResponseObject, error) {
	if err := h.S.Users.RemovePhoto(ctx); err != nil {
		return nil, err
	}
	return RemoveMyPhoto204Response{}, nil
}

func (h *Handlers) GetTrends(ctx context.Context, _ GetTrendsRequestObject) (GetTrendsResponseObject, error) {
	now := time.Now()
	tags, err := h.S.Search.Hashtags(ctx, now.Add(-content.TrendWindow), trendSize)
	if err != nil {
		return nil, err
	}
	sounds, err := h.S.Content.TrendingSounds(ctx, now, trendSize)
	if err != nil {
		return nil, err
	}
	out := Trends{Hashtags: make([]TrendingHashtag, len(tags)), Sounds: make([]Sound, len(sounds))}
	for i, t := range tags {
		out.Hashtags[i] = TrendingHashtag{Tag: t.Tag, VideoCount: t.Videos}
	}
	for i, s := range sounds {
		out.Sounds[i] = h.soundOut(s)
	}
	return GetTrends200JSONResponse(out), nil
}

func (h *Handlers) SearchSounds(ctx context.Context, req SearchSoundsRequestObject) (SearchSoundsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	p, err := h.S.Content.SearchSounds(ctx, req.Params.Q, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Sound, len(p.Items))
	for i, s := range p.Items {
		items[i] = h.soundOut(s)
	}
	return SearchSounds200JSONResponse{Items: items, NextCursor: p.NextCursor}, nil
}

// liveSearchPeople is how many matching people a LIVE search also looks at.
const liveSearchPeople = 20

func (h *Handlers) SearchLive(ctx context.Context, req SearchLiveRequestObject) (SearchLiveResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	if limited, err := h.searchLimited(ctx); err != nil || limited {
		return SearchLive200JSONResponse{Items: []LiveStream{}}, err
	}
	people, err := h.S.Search.Users(ctx, req.Params.Q, nil, liveSearchPeople)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(people.Items))
	for i, u := range people.Items {
		ids[i] = u.ID
	}
	p, err := h.S.Live.Search(ctx, req.Params.Q, ids, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return SearchLive200JSONResponse(liveStreamPage(p)), nil
}

func (h *Handlers) GetSound(ctx context.Context, req GetSoundRequestObject) (GetSoundResponseObject, error) {
	s, err := h.S.Content.Sound(ctx, req.SoundId)
	if err != nil {
		return nil, err
	}
	return GetSound200JSONResponse(h.soundOut(s)), nil
}

func (h *Handlers) ListSoundVideos(ctx context.Context, req ListSoundVideosRequestObject) (ListSoundVideosResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	p, err := h.S.Content.SoundVideos(ctx, req.SoundId, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListSoundVideos200JSONResponse(h.videoPage(p)), nil
}

func (h *Handlers) ListUserPlaylists(ctx context.Context, req ListUserPlaylistsRequestObject) (ListUserPlaylistsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	if _, err := h.S.Users.Get(ctx, req.UserId); err != nil {
		return nil, err
	}
	if hide, err := h.hidden(ctx, req.UserId); err != nil || hide {
		return ListUserPlaylists200JSONResponse{Items: []Playlist{}}, err
	}
	p, err := h.S.Content.Playlists(ctx, req.UserId, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Playlist, len(p.Items))
	for i, x := range p.Items {
		items[i] = playlistOut(x)
	}
	return ListUserPlaylists200JSONResponse{Items: items, NextCursor: p.NextCursor}, nil
}

func (h *Handlers) CreatePlaylist(ctx context.Context, req CreatePlaylistRequestObject) (CreatePlaylistResponseObject, error) {
	if _, err := h.S.Users.Me(ctx); err != nil { // the profile shows it
		return nil, err
	}
	p, err := h.S.Content.CreatePlaylist(ctx, req.Body.Name)
	if err != nil {
		return nil, err
	}
	return CreatePlaylist201JSONResponse(playlistOut(p)), nil
}

func (h *Handlers) GetPlaylist(ctx context.Context, req GetPlaylistRequestObject) (GetPlaylistResponseObject, error) {
	p, err := h.S.Content.Playlist(ctx, req.PlaylistId)
	if err != nil {
		return nil, err
	}
	return GetPlaylist200JSONResponse(playlistOut(p)), nil
}

func (h *Handlers) RenamePlaylist(ctx context.Context, req RenamePlaylistRequestObject) (RenamePlaylistResponseObject, error) {
	p, err := h.S.Content.RenamePlaylist(ctx, req.PlaylistId, req.Body.Name)
	if err != nil {
		return nil, err
	}
	return RenamePlaylist200JSONResponse(playlistOut(p)), nil
}

func (h *Handlers) DeletePlaylist(ctx context.Context, req DeletePlaylistRequestObject) (DeletePlaylistResponseObject, error) {
	if err := h.S.Content.DeletePlaylist(ctx, req.PlaylistId); err != nil {
		return nil, err
	}
	return DeletePlaylist204Response{}, nil
}

func (h *Handlers) ListPlaylistVideos(ctx context.Context, req ListPlaylistVideosRequestObject) (ListPlaylistVideosResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	p, err := h.S.Content.PlaylistVideos(ctx, req.PlaylistId, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	return ListPlaylistVideos200JSONResponse(h.videoPage(p)), nil
}

func (h *Handlers) AddPlaylistVideo(ctx context.Context, req AddPlaylistVideoRequestObject) (AddPlaylistVideoResponseObject, error) {
	p, err := h.S.Content.AddToPlaylist(ctx, req.PlaylistId, req.VideoId)
	if err != nil {
		return nil, err
	}
	return AddPlaylistVideo200JSONResponse(playlistOut(p)), nil
}

func (h *Handlers) RemovePlaylistVideo(ctx context.Context, req RemovePlaylistVideoRequestObject) (RemovePlaylistVideoResponseObject, error) {
	p, err := h.S.Content.RemoveFromPlaylist(ctx, req.PlaylistId, req.VideoId)
	if err != nil {
		return nil, err
	}
	return RemovePlaylistVideo200JSONResponse(playlistOut(p)), nil
}
