package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/content"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Admin portal: user directory, account enforcement and the content list
// (ADR 0022). Each service checks the moderator role and step-up MFA.

func standingOut(st authz.Standing) *AccountStanding {
	if st.Status == "" {
		return nil
	}
	return &AccountStanding{Status: StandingStatus(st.Status), Reason: st.Reason, Until: st.Until}
}

func (h *Handlers) apiUser(u users.User) User {
	return User{Id: u.ID, Handle: u.Handle, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt, PhotoUrl: h.photoURL(u)}
}

func (h *Handlers) ListAdminUsers(ctx context.Context, req ListAdminUsersRequestObject) (ListAdminUsersResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	limit := httpx.PageSize(req.Params.Limit)
	out := ListAdminUsers200JSONResponse{Items: []AdminUser{}}
	if req.Params.Standing != nil {
		page, err := h.S.Moderation.Accounts(ctx, string(*req.Params.Standing), after, limit)
		if err != nil {
			return nil, err
		}
		for _, e := range page.Items {
			u, err := h.S.Users.Get(ctx, e.UserID)
			if err != nil {
				// A standing for an account whose profile was never created:
				// show the ID alone.
				u = users.User{ID: e.UserID}
			}
			out.Items = append(out.Items, AdminUser{User: h.apiUser(u), Standing: standingOut(e.Standing)})
		}
		out.NextCursor = page.NextCursor
		return out, nil
	}
	q := ""
	if req.Params.Q != nil {
		q = *req.Params.Q
	}
	page, err := h.S.Users.Search(ctx, q, after, limit)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(page.Items))
	for i, u := range page.Items {
		ids[i] = u.ID
	}
	st, err := h.S.Moderation.Standings(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, u := range page.Items {
		out.Items = append(out.Items, AdminUser{User: h.apiUser(u), Standing: standingOut(st[u.ID])})
	}
	out.NextCursor = page.NextCursor
	return out, nil
}

func (h *Handlers) GetStandingCounts(ctx context.Context, _ GetStandingCountsRequestObject) (GetStandingCountsResponseObject, error) {
	c, err := h.S.Moderation.StandingCounts(ctx)
	if err != nil {
		return nil, err
	}
	return GetStandingCounts200JSONResponse{Restricted: c[authz.StandingRestricted], Suspended: c[authz.StandingSuspended], Banned: c[authz.StandingBanned]}, nil
}

func (h *Handlers) adminUserDetail(ctx context.Context, a moderation.Account) (AdminUserDetail, error) {
	u, err := h.S.Users.Get(ctx, a.UserID)
	if err != nil {
		return AdminUserDetail{}, err
	}
	stats, err := h.S.Social.ProfileStats(ctx, a.UserID)
	if err != nil {
		return AdminUserDetail{}, err
	}
	total, published, err := h.S.Content.CountByCreator(ctx, a.UserID)
	if err != nil {
		return AdminUserDetail{}, err
	}
	out := AdminUserDetail{User: h.apiUser(u), Standing: standingOut(a.Standing), Strikes: a.Strikes,
		ReportsTotal: a.ReportsTotal, ReportsOpen: a.ReportsOpen, Followers: stats.Followers, Following: stats.Following,
		VideosTotal: total, VideosPublished: published, Actions: make([]AccountAction, len(a.Actions))}
	for i, x := range a.Actions {
		out.Actions[i] = AccountAction{Id: x.ID, Action: AccountActionKind(x.Action), Reason: x.Reason, Note: x.Note,
			Until: x.Until, ActorId: x.ActorID, CreatedAt: x.CreatedAt, VoidedAt: x.VoidedAt}
	}
	return out, nil
}

func (h *Handlers) GetAdminUser(ctx context.Context, req GetAdminUserRequestObject) (GetAdminUserResponseObject, error) {
	a, err := h.S.Moderation.Account(ctx, req.UserId)
	if err != nil {
		return nil, err
	}
	d, err := h.adminUserDetail(ctx, a)
	if err != nil {
		return nil, err
	}
	return GetAdminUser200JSONResponse(d), nil
}

func (h *Handlers) ActOnAccount(ctx context.Context, req ActOnAccountRequestObject) (ActOnAccountResponseObject, error) {
	in := moderation.NewAccountAction{Action: string(req.Body.Action), Reason: req.Body.Reason}
	if req.Body.Note != nil {
		in.Note = *req.Body.Note
	}
	if req.Body.Days != nil {
		in.Days = *req.Body.Days
	}
	a, err := h.S.Moderation.Act(ctx, req.UserId, in)
	if err != nil {
		return nil, err
	}
	d, err := h.adminUserDetail(ctx, a)
	if err != nil {
		return nil, err
	}
	return ActOnAccount200JSONResponse(d), nil
}

func (h *Handlers) RemoveUserPhoto(ctx context.Context, req RemoveUserPhotoRequestObject) (RemoveUserPhotoResponseObject, error) {
	if err := h.S.Moderation.RemovePhoto(ctx, req.UserId, req.Body.Reason); err != nil {
		return nil, err
	}
	return RemoveUserPhoto204Response{}, nil
}

func (h *Handlers) ListAdminVideos(ctx context.Context, req ListAdminVideosRequestObject) (ListAdminVideosResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	f := content.AdminFilter{}
	if req.Params.Q != nil {
		f.Query = *req.Params.Q
	}
	if req.Params.State != nil {
		f.State = content.State(*req.Params.State)
	}
	if req.Params.CreatorId != nil {
		f.CreatorID = *req.Params.CreatorId
	}
	page, err := h.S.Content.AdminList(ctx, f, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(page.Items))
	for i, v := range page.Items {
		ids[i] = v.ID
	}
	views, err := h.S.Analytics.ViewCounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	reports, err := h.S.Moderation.ReportCounts(ctx, ids)
	if err != nil {
		return nil, err
	}
	handles := map[uuid.UUID]string{}
	out := ListAdminVideos200JSONResponse{Items: make([]AdminVideo, len(page.Items)), NextCursor: page.NextCursor}
	for i, v := range page.Items {
		hd, ok := handles[v.CreatorID]
		if !ok {
			if u, err := h.S.Users.Get(ctx, v.CreatorID); err == nil {
				hd = u.Handle
			}
			handles[v.CreatorID] = hd
		}
		out.Items[i] = AdminVideo{Video: h.videoOut(v), CreatorHandle: hd, Views: views[v.ID], Reports: reports[v.ID]}
	}
	return out, nil
}

func (h *Handlers) RemoveVideo(ctx context.Context, req RemoveVideoRequestObject) (RemoveVideoResponseObject, error) {
	v, err := h.S.Moderation.TakeDown(ctx, req.VideoId, req.Body.Reason, req.Body.Strike)
	if err != nil {
		return nil, err
	}
	return RemoveVideo200JSONResponse(h.videoOut(v)), nil
}

func (h *Handlers) RestoreVideo(ctx context.Context, req RestoreVideoRequestObject) (RestoreVideoResponseObject, error) {
	v, err := h.S.Moderation.Restore(ctx, req.VideoId, req.Body.Reason)
	if err != nil {
		return nil, err
	}
	return RestoreVideo200JSONResponse(h.videoOut(v)), nil
}
