package api

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// Settings, screen time and family pairing (ADR 0042). The API and module
// types share JSON names, so they convert through JSON.

func convert[T any](in any) (T, error) {
	var out T
	b, err := json.Marshal(in)
	if err == nil {
		err = json.Unmarshal(b, &out)
	}
	return out, err
}

func accountOut(a users.Account) (AccountSettings, error) {
	out := AccountSettings{ManagedBy: a.ManagedBy}
	var err error
	if out.Settings, err = convert[Settings](a.Settings); err != nil {
		return out, err
	}
	if out.Effective, err = convert[Settings](a.Effective); err != nil {
		return out, err
	}
	if a.Controls != nil {
		c, err := convert[FamilyControls](*a.Controls)
		if err != nil {
			return out, err
		}
		out.Controls = &c
	}
	return out, nil
}

func (h *Handlers) GetSettings(ctx context.Context, _ GetSettingsRequestObject) (GetSettingsResponseObject, error) {
	a, err := h.S.Users.Settings(ctx)
	if err != nil {
		return nil, err
	}
	out, err := accountOut(a)
	return GetSettings200JSONResponse(out), err
}

func (h *Handlers) PutSettings(ctx context.Context, req PutSettingsRequestObject) (PutSettingsResponseObject, error) {
	in, err := convert[users.Settings](req.Body)
	if err != nil {
		return nil, err
	}
	a, err := h.S.Users.PutSettings(ctx, in)
	if err != nil {
		return nil, err
	}
	if !a.Effective.Privacy.PrivateAccount {
		// Going public lets in everyone who was waiting (ADR 0063).
		if err := h.S.Social.AcceptAllFollows(ctx); err != nil {
			return nil, err
		}
	}
	out, err := accountOut(a)
	return PutSettings200JSONResponse(out), err
}

func screenTimeOut(s users.ScreenTime) ScreenTime {
	out := ScreenTime{Days: make([]ScreenTimeDay, len(s.Days)), ThisWeekAverage: s.ThisWeekAverage, LastWeekAverage: s.LastWeekAverage, DailyLimitMinutes: s.DailyLimit}
	for i, d := range s.Days {
		out.Days[i] = ScreenTimeDay{Seconds: d.Seconds}
		out.Days[i].Day.Time = d.Day
	}
	return out
}

func (h *Handlers) GetScreenTime(ctx context.Context, _ GetScreenTimeRequestObject) (GetScreenTimeResponseObject, error) {
	s, err := h.S.Users.ScreenTime(ctx)
	if err != nil {
		return nil, err
	}
	return GetScreenTime200JSONResponse(screenTimeOut(s)), nil
}

func (h *Handlers) RecordScreenTime(ctx context.Context, req RecordScreenTimeRequestObject) (RecordScreenTimeResponseObject, error) {
	if err := h.S.Users.RecordScreenTime(ctx, req.Day.Time, req.Body.Seconds); err != nil {
		return nil, err
	}
	return RecordScreenTime204Response{}, nil
}

func (h *Handlers) CreateFamilyInvite(ctx context.Context, _ CreateFamilyInviteRequestObject) (CreateFamilyInviteResponseObject, error) {
	code, exp, err := h.S.Users.FamilyInvite(ctx)
	if err != nil {
		return nil, err
	}
	return CreateFamilyInvite201JSONResponse{Code: code, ExpiresAt: exp}, nil
}

func familyLinkOut(l users.FamilyLink) FamilyLink {
	return FamilyLink{ParentId: l.ParentID, TeenId: l.TeenID, CreatedAt: l.CreatedAt, Controls: FamilyControls{
		DailyLimitMinutes: FamilyControlsDailyLimitMinutes(l.Controls.DailyLimitMinutes), RestrictedMode: l.Controls.RestrictedMode,
		DirectMessagesOff: l.Controls.DirectMessagesOff, SearchLimited: l.Controls.SearchLimited,
	}}
}

func (h *Handlers) JoinFamily(ctx context.Context, req JoinFamilyRequestObject) (JoinFamilyResponseObject, error) {
	l, err := h.S.Users.JoinFamily(ctx, req.Body.Code)
	if err != nil {
		return nil, err
	}
	return JoinFamily201JSONResponse(familyLinkOut(l)), nil
}

func (h *Handlers) GetFamily(ctx context.Context, _ GetFamilyRequestObject) (GetFamilyResponseObject, error) {
	teens, parent, err := h.S.Users.Family(ctx)
	if err != nil {
		return nil, err
	}
	out := GetFamily200JSONResponse{Teens: make([]FamilyLink, len(teens))}
	for i, t := range teens {
		out.Teens[i] = familyLinkOut(t)
	}
	if parent != nil {
		p := familyLinkOut(*parent)
		out.Parent = &p
	}
	return out, nil
}

func (h *Handlers) SetFamilyControls(ctx context.Context, req SetFamilyControlsRequestObject) (SetFamilyControlsResponseObject, error) {
	b := req.Body
	l, err := h.S.Users.SetControls(ctx, req.TeenId, users.Controls{DailyLimitMinutes: int(b.DailyLimitMinutes), RestrictedMode: b.RestrictedMode,
		DirectMessagesOff: b.DirectMessagesOff, SearchLimited: b.SearchLimited})
	if err != nil {
		return nil, err
	}
	return SetFamilyControls200JSONResponse(familyLinkOut(l)), nil
}

func (h *Handlers) UnpairFamily(ctx context.Context, req UnpairFamilyRequestObject) (UnpairFamilyResponseObject, error) {
	if err := h.S.Users.Unpair(ctx, req.TeenId); err != nil {
		return nil, err
	}
	return UnpairFamily204Response{}, nil
}

func (h *Handlers) GetTeenScreenTime(ctx context.Context, req GetTeenScreenTimeRequestObject) (GetTeenScreenTimeResponseObject, error) {
	s, err := h.S.Users.TeenScreenTime(ctx, req.TeenId)
	if err != nil {
		return nil, err
	}
	return GetTeenScreenTime200JSONResponse(screenTimeOut(s)), nil
}

// hidden says whether owner's videos and playlists are hidden from the
// caller: a closed account (ADR 0066), or a private one
// seen by someone who does not follow it.
func (h *Handlers) hidden(ctx context.Context, owner uuid.UUID) (bool, error) {
	if closed, err := h.S.Users.ClosedAmong(ctx, []uuid.UUID{owner}); err != nil || len(closed) > 0 {
		return true, err
	}
	private, err := h.S.Users.Private(ctx, owner)
	if err != nil || !private {
		return false, err
	}
	p, err := authz.FromContext(ctx)
	if err != nil {
		return true, nil //nolint:nilerr // anonymous callers see nothing private
	}
	if p.UserID == owner {
		return false, nil
	}
	f, err := h.S.Social.Follows(ctx, p.UserID, owner)
	return !f, err
}

// searchLimited says whether a parent turned off people and LIVE search.
func (h *Handlers) searchLimited(ctx context.Context) (bool, error) {
	a, err := h.S.Users.Settings(ctx)
	if err != nil {
		return false, err
	}
	return a.Controls != nil && a.Controls.SearchLimited, nil
}

// keep says whether a feed video passes the caller's keyword filter.
func keep(caption string, keywords []string) bool {
	c := strings.ToLower(caption)
	for _, k := range keywords {
		if strings.Contains(c, k) {
			return false
		}
	}
	return true
}
