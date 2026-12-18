package api

import (
	"context"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

func (h *Handlers) RecordVideoView(ctx context.Context, req RecordVideoViewRequestObject) (RecordVideoViewResponseObject, error) {
	if req.Body.StartMs != nil && h.VideoStart != nil {
		h.VideoStart(time.Duration(*req.Body.StartMs) * time.Millisecond)
	}
	if err := h.S.Analytics.RecordView(ctx, req.VideoId, string(req.Body.Source), time.Duration(req.Body.WatchedMs)*time.Millisecond); err != nil {
		return nil, err
	}
	return RecordVideoView204Response{}, nil
}

func (h *Handlers) RecordProfileView(ctx context.Context, req RecordProfileViewRequestObject) (RecordProfileViewResponseObject, error) {
	if err := h.S.Analytics.RecordProfileView(ctx, req.UserId); err != nil {
		return nil, err
	}
	return RecordProfileView204Response{}, nil
}

func (h *Handlers) GetCreatorAnalytics(ctx context.Context, req GetCreatorAnalyticsRequestObject) (GetCreatorAnalyticsResponseObject, error) {
	days := 7
	if req.Params.Days != nil {
		days = int(*req.Params.Days)
	}
	o, err := h.S.Analytics.Overview(ctx, days, time.Now())
	if err != nil {
		return nil, err
	}
	m := func(v, prev int64) AnalyticsMetric { return AnalyticsMetric{Value: v, Previous: prev} }
	out := GetCreatorAnalytics200JSONResponse{
		Days: o.Days, From: o.From, To: o.To, AvgWatchMs: o.AvgWatchMs,
		VideoViews: m(o.VideoViews.Value, o.VideoViews.Previous), ProfileViews: m(o.ProfileViews.Value, o.ProfileViews.Previous),
		Likes: m(o.Likes.Value, o.Likes.Previous), Comments: m(o.Comments.Value, o.Comments.Previous),
		NewFollowers: m(o.NewFollowers.Value, o.NewFollowers.Previous),
	}
	for _, d := range o.Daily {
		out.Daily = append(out.Daily, struct {
			Comments int64              `json:"comments"`
			Date     openapi_types.Date `json:"date"`
			Follows  int64              `json:"follows"`
			Likes    int64              `json:"likes"`
			Views    int64              `json:"views"`
		}{Comments: d.Comments, Date: openapi_types.Date{Time: d.Date}, Follows: d.Follows, Likes: d.Likes, Views: d.Views})
	}
	out.Sources = make([]struct {
		Source CreatorAnalyticsSourcesSource `json:"source"`
		Views  int64                         `json:"views"`
	}, len(o.Sources))
	for i, s := range o.Sources {
		out.Sources[i].Source, out.Sources[i].Views = CreatorAnalyticsSourcesSource(s.Source), s.Views
	}
	out.TopVideos = make([]struct {
		AvgWatchMs int64              `json:"avg_watch_ms"`
		VideoId    openapi_types.UUID `json:"video_id"`
		Views      int64              `json:"views"`
	}, len(o.TopVideos))
	for i, t := range o.TopVideos {
		out.TopVideos[i].AvgWatchMs, out.TopVideos[i].VideoId, out.TopVideos[i].Views = t.AvgWatchMs, t.VideoID, t.Views
	}
	return out, nil
}
