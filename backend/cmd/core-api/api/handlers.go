package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/benjipro-bayou/loop-media/backend/internal/admin"
	"github.com/benjipro-bayou/loop-media/backend/internal/ads"
	"github.com/benjipro-bayou/loop-media/backend/internal/analytics"
	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/coins"
	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/erasure"
	"github.com/benjipro-bayou/loop-media/backend/internal/feed"
	"github.com/benjipro-bayou/loop-media/backend/internal/helpdesk"
	"github.com/benjipro-bayou/loop-media/backend/internal/identity"
	"github.com/benjipro-bayou/loop-media/backend/internal/integrations"
	"github.com/benjipro-bayou/loop-media/backend/internal/live"
	"github.com/benjipro-bayou/loop-media/backend/internal/messages"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/notifications"
	"github.com/benjipro-bayou/loop-media/backend/internal/payments"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/realtime"
	"github.com/benjipro-bayou/loop-media/backend/internal/search"
	"github.com/benjipro-bayou/loop-media/backend/internal/shop"
	"github.com/benjipro-bayou/loop-media/backend/internal/social"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Services are the domain modules core-api serves. Handlers only map
// between the generated contract types and module types; every rule,
// including authorization, lives in the modules.
type Services struct {
	Closures      *erasure.Service
	Users         users.Service
	Content       content.Service
	Feed          feed.Service
	Social        social.Service
	Moderation    moderation.Service
	Notifications notifications.Service
	Messages      messages.Service
	Search        search.Service
	Payments      payments.Service
	Coins         coins.Service
	Shop          shop.Service
	Integrations  integrations.Service
	Audit         AuditTrail
	Helpdesk      helpdesk.Service
	Ads           ads.Service
	Live          live.Service
	Analytics     analytics.Service
	Rules         rules.Admin
	Logs          admin.Logs
	Health        admin.HealthChecker
	DeadLetters   admin.DeadLetters
	Roles         identity.Service
	// Events holds the open event streams (ADR 0032); nil disables them.
	Events *realtime.Hub
}

// AuditTrail reads the audit log (audit.Trail).
type AuditTrail interface {
	List(ctx context.Context, f audit.Filter, after *httpx.Cursor, limit int) (httpx.Page[audit.Event], error)
}

// Handlers implements StrictServerInterface.
type Handlers struct {
	S Services
	// MediaBaseURL is the public URL of the media bucket, without a
	// trailing slash, e.g. https://loop.example/media.
	MediaBaseURL string
	// VideoStart, when set, receives video start times the apps report
	// with views (the video-start SLO, ADR 0055).
	VideoStart func(time.Duration)
}

var _ StrictServerInterface = (*Handlers)(nil)

func (h *Handlers) videoOut(v content.Video) Video {
	out := Video{Id: v.ID, CreatorId: v.CreatorID, State: VideoState(v.State), Caption: v.Caption,
		CreatedAt: v.CreatedAt, PublishedAt: v.PublishedAt}
	// Files are served only while the video is published, or held for
	// review (Get shows those only to the creator and moderators).
	if v.Media != nil && (v.State == content.StatePublished || v.State == content.StateInReview) && h.MediaBaseURL != "" {
		base := h.MediaBaseURL + "/" + v.Media.Prefix + "/"
		p := Playback{HlsUrl: base + "master.m3u8", ThumbnailUrl: base + "thumb.jpg", DurationMs: v.Media.DurationMS}
		if v.Media.Width > 0 && v.Media.Height > 0 {
			p.Width, p.Height = &v.Media.Width, &v.Media.Height
		}
		out.Playback = &p
	}
	if v.RejectReason != "" {
		r := VideoRejectReason(v.RejectReason)
		out.RejectReason = &r
	}
	out.SoundId = v.SoundID
	if o := v.Options; o.Audience != "" {
		a := VideoAudience(o.Audience)
		out.Audience, out.AllowComments, out.AllowDuet = &a, &o.AllowComments, &o.AllowDuet
		if o.Location != "" {
			out.Location = &o.Location
		}
		out.PublishAt = o.PublishAt
	}
	if r := v.Remix; r != nil {
		out.Remix = &RemixRef{VideoId: r.Of, Kind: RemixRefKind(r.Kind)}
	}
	return out
}

func (h *Handlers) UpdateVideoOptions(ctx context.Context, req UpdateVideoOptionsRequestObject) (UpdateVideoOptionsResponseObject, error) {
	in := content.OptionsPatch{AllowComments: req.Body.AllowComments, AllowDuet: req.Body.AllowDuet, Location: req.Body.Location, Caption: req.Body.Caption}
	if req.Body.Audience != nil {
		a := string(*req.Body.Audience)
		in.Audience = &a
	}
	v, err := h.S.Content.UpdateOptions(ctx, req.VideoId, in)
	if err != nil {
		return nil, err
	}
	return UpdateVideoOptions200JSONResponse(h.videoOut(v)), nil
}

func payoutOut(p payments.Payout) Payout {
	return Payout{Id: p.ID, PayeeId: p.PayeeID, Amount: Money{Currency: p.Amount.Currency, MinorUnits: p.Amount.MinorUnits},
		Reference: p.Reference, Status: PayoutStatus(p.Status), RequestedBy: p.RequestedBy, ApprovedBy: p.ApprovedBy, CreatedAt: p.CreatedAt}
}

func connectorOut(c integrations.Connector) Connector {
	return Connector{Id: c.ID, Name: c.Name, Kind: ConnectorKind(c.Kind), ActiveVersion: c.ActiveVersion, CreatedAt: c.CreatedAt}
}

func (h *Handlers) GetCurrentUser(ctx context.Context, _ GetCurrentUserRequestObject) (GetCurrentUserResponseObject, error) {
	u, err := h.S.Users.Me(ctx)
	if err != nil {
		return nil, err
	}
	out := h.userOut(u)
	if c, err := h.S.Closures.Lookup(ctx, u.ID); err != nil {
		return nil, err
	} else if c != nil {
		closure := closureOut(*c)
		out.Closure = &closure
	}
	return GetCurrentUser200JSONResponse(out), nil
}

func (h *Handlers) StartVideoUpload(ctx context.Context, req StartVideoUploadRequestObject) (StartVideoUploadResponseObject, error) {
	in := content.StartUpload{ContentType: string(req.Body.ContentType), SizeBytes: req.Body.SizeBytes}
	if req.Body.Caption != nil {
		in.Caption = *req.Body.Caption
	}
	if l := req.Body.Look; l != nil && (l.Filter != nil || l.Smooth != nil || l.Brighten != nil || l.Slim != nil || l.Effect != nil || l.Mask != nil) {
		b, err := json.Marshal(l)
		if err != nil {
			return nil, err
		}
		in.Look = b
	}
	in.SoundID = req.Body.SoundId
	if ed := req.Body.Edit; ed != nil {
		b, err := json.Marshal(ed)
		if err != nil {
			return nil, err
		}
		if string(b) != "{}" {
			in.Edit = b
		}
	}
	if r := req.Body.Remix; r != nil {
		in.Remix = &content.Remix{Of: r.VideoId, Kind: string(r.Kind)}
		if r.Layout != nil {
			in.Remix.Layout = string(*r.Layout)
		}
		if r.Swap != nil {
			in.Remix.Swap = *r.Swap
		}
		if r.StitchMs != nil {
			in.Remix.StitchMS = *r.StitchMs
		}
	}
	b := req.Body
	if b.Audience != nil || b.AllowComments != nil || b.AllowDuet != nil || b.Location != nil || b.CoverMs != nil || b.PublishAt != nil {
		o := content.DefaultOptions()
		if b.Audience != nil {
			o.Audience = string(*b.Audience)
		}
		if b.AllowComments != nil {
			o.AllowComments = *b.AllowComments
		}
		if b.AllowDuet != nil {
			o.AllowDuet = *b.AllowDuet
		}
		if b.Location != nil {
			o.Location = *b.Location
		}
		o.CoverMS, o.PublishAt = b.CoverMs, b.PublishAt
		in.Options = &o
	}
	t, err := h.S.Content.StartUpload(ctx, in)
	if err != nil {
		return nil, err
	}
	return StartVideoUpload201JSONResponse{VideoId: t.VideoID, UploadUrl: t.UploadURL, UploadMethod: PUT,
		RequiredHeaders: t.RequiredHeaders, ExpiresAt: t.ExpiresAt}, nil
}

func (h *Handlers) GetVideo(ctx context.Context, req GetVideoRequestObject) (GetVideoResponseObject, error) {
	v, err := h.S.Content.Get(ctx, req.VideoId)
	if err != nil {
		return nil, err
	}
	return GetVideo200JSONResponse(h.videoOut(v)), nil
}

func (h *Handlers) CompleteVideoUpload(ctx context.Context, req CompleteVideoUploadRequestObject) (CompleteVideoUploadResponseObject, error) {
	v, err := h.S.Content.CompleteUpload(ctx, req.VideoId)
	if err != nil {
		return nil, err
	}
	return CompleteVideoUpload202JSONResponse(h.videoOut(v)), nil
}

func (h *Handlers) GetFeed(ctx context.Context, req GetFeedRequestObject) (GetFeedResponseObject, error) {
	page, err := h.S.Feed.Feed(ctx, req.Params.Cursor, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	keywords := h.keywords(ctx)
	items := make([]Video, 0, len(page.Items))
	for _, it := range page.Items {
		if it.Promotion == nil && !keep(it.Video.Caption, keywords) {
			continue
		}
		v := h.videoOut(it.Video)
		if p := it.Promotion; p != nil {
			v.Promotion = &Promotion{CampaignId: p.CampaignID, AdvertiserName: p.AdvertiserName, LandingUrl: p.LandingURL}
		}
		items = append(items, v)
	}
	return GetFeed200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

// keywords is the caller's keyword filter (ADR 0042), which leaves videos
// out of a feed page; the cursor still moves past them.
func (h *Handlers) keywords(ctx context.Context) []string {
	a, err := h.S.Users.Settings(ctx)
	if err != nil {
		return nil
	}
	return a.Effective.Content.Keywords
}

// GetFollowingFeed lists new videos of everyone the caller follows (ADR 0065).
func (h *Handlers) GetFollowingFeed(ctx context.Context, req GetFollowingFeedRequestObject) (GetFollowingFeedResponseObject, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return nil, err
	}
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	followed, friends, err := h.S.Social.FollowedIDs(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Content.ListFrom(ctx, followed, friends, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	keywords := h.keywords(ctx)
	items := make([]Video, 0, len(page.Items))
	for _, v := range page.Items {
		if keep(v.Caption, keywords) {
			items = append(items, h.videoOut(v))
		}
	}
	return GetFollowingFeed200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) RequestPayout(ctx context.Context, req RequestPayoutRequestObject) (RequestPayoutResponseObject, error) {
	p, err := h.S.Payments.RequestPayout(ctx, payments.PayoutRequest{
		PayeeID: req.Body.PayeeId, Reference: req.Body.Reference,
		Amount: payments.Money{Currency: req.Body.Amount.Currency, MinorUnits: req.Body.Amount.MinorUnits},
	})
	if err != nil {
		return nil, err
	}
	return RequestPayout201JSONResponse(payoutOut(p)), nil
}

func (h *Handlers) ApprovePayout(ctx context.Context, req ApprovePayoutRequestObject) (ApprovePayoutResponseObject, error) {
	p, err := h.S.Payments.ApprovePayout(ctx, req.PayoutId)
	if err != nil {
		return nil, err
	}
	return ApprovePayout200JSONResponse(payoutOut(p)), nil
}

func (h *Handlers) ListConnectors(ctx context.Context, req ListConnectorsRequestObject) (ListConnectorsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	page, err := h.S.Integrations.List(ctx, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	items := make([]Connector, len(page.Items))
	for i, c := range page.Items {
		items[i] = connectorOut(c)
	}
	return ListConnectors200JSONResponse{Items: items, NextCursor: page.NextCursor}, nil
}

func (h *Handlers) CreateConnector(ctx context.Context, req CreateConnectorRequestObject) (CreateConnectorResponseObject, error) {
	c, err := h.S.Integrations.Create(ctx, req.Body.Name, string(req.Body.Kind))
	if err != nil {
		return nil, err
	}
	return CreateConnector201JSONResponse(connectorOut(c)), nil
}

func (h *Handlers) CreateConnectorVersion(ctx context.Context, req CreateConnectorVersionRequestObject) (CreateConnectorVersionResponseObject, error) {
	settings := make(map[string]any, len(req.Body.Settings))
	for k, v := range req.Body.Settings {
		raw, err := v.MarshalJSON()
		if err != nil {
			return nil, httpx.Validation("", httpx.FieldError{Field: "settings." + k, Message: "is not a string, number or boolean"})
		}
		var val any
		if err := json.Unmarshal(raw, &val); err != nil {
			return nil, httpx.Validation("", httpx.FieldError{Field: "settings." + k, Message: "is not a string, number or boolean"})
		}
		settings[k] = val
	}
	v, err := h.S.Integrations.CreateVersion(ctx, req.ConnectorId, integrations.VersionInput{
		BaseURL: req.Body.BaseUrl, Settings: settings, SecretRefs: req.Body.SecretRefs,
	})
	if err != nil {
		return nil, err
	}
	return CreateConnectorVersion201JSONResponse{Id: v.ID, ConnectorId: v.ConnectorID, Number: v.Number,
		State: ConnectorVersionState(v.State), BaseUrl: v.BaseURL, Settings: v.Settings, SecretRefs: v.SecretRefs,
		CreatedBy: v.CreatedBy, CreatedAt: v.CreatedAt}, nil
}
