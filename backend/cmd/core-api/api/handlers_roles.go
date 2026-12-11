package api

import (
	"context"

	"github.com/benjipro-bayou/loop-media/backend/internal/identity"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Roles & access (ADR 0026): staff roles held in Keycloak, managed by
// admins, with a second admin for sensitive grants.

func accessRequestOut(r identity.AccessRequest) AccessRequest {
	out := AccessRequest{Id: r.ID, UserId: r.UserID, Username: r.Username, Role: StaffRole(r.Role), Reason: r.Reason, RequestedBy: r.RequestedBy,
		Status: AccessRequestStatus(r.Status), DecisionNote: r.DecisionNote, CreatedAt: r.CreatedAt, DecidedAt: r.DecidedAt}
	if r.DecidedBy.Valid {
		id := r.DecidedBy.UUID
		out.DecidedBy = &id
	}
	return out
}

func (h *Handlers) GetRoleMatrix(ctx context.Context, _ GetRoleMatrixRequestObject) (GetRoleMatrixResponseObject, error) {
	m, err := h.S.Roles.Matrix(ctx)
	if err != nil {
		return nil, err
	}
	out := GetRoleMatrix200JSONResponse{Permissions: make([]RolePermission, len(m.Permissions)), Roles: make([]RoleColumn, len(m.Roles))}
	for i, p := range m.Permissions {
		out.Permissions[i] = RolePermission{Key: p.Key, Label: p.Label, Note: p.Note}
	}
	for i, r := range m.Roles {
		lv := make(map[string]RoleLevel, len(r.Levels))
		for k, l := range r.Levels {
			lv[k] = RoleLevel(l)
		}
		out.Roles[i] = RoleColumn{Role: StaffRole(r.Role), Description: r.Description, Sensitive: r.Sensitive, Members: int32(min(r.Members, 1<<30)), Levels: lv} // #nosec G115 -- clamped
	}
	return out, nil
}

func (h *Handlers) ListStaff(ctx context.Context, req ListStaffRequestObject) (ListStaffResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	var q, role string
	if req.Params.Q != nil {
		q = *req.Params.Q
	}
	if req.Params.Role != nil {
		role = string(*req.Params.Role)
	}
	page, err := h.S.Roles.Staff(ctx, q, role, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	out := ListStaff200JSONResponse{Items: make([]StaffMember, len(page.Items)), NextCursor: page.NextCursor}
	for i, m := range page.Items {
		roles := make([]StaffRole, len(m.Roles))
		for j, r := range m.Roles {
			roles[j] = StaffRole(r)
		}
		out.Items[i] = StaffMember{Id: m.ID, Username: m.Username, Email: m.Email, Enabled: m.Enabled, Otp: m.OTP, CreatedAt: m.CreatedAt, Roles: roles}
	}
	return out, nil
}

func (h *Handlers) GrantRole(ctx context.Context, req GrantRoleRequestObject) (GrantRoleResponseObject, error) {
	r, err := h.S.Roles.Grant(ctx, req.Body.Username, string(req.Body.Role), req.Body.Reason)
	if err != nil {
		return nil, err
	}
	out := GrantRole200JSONResponse{Status: RoleGrantResultStatus(r.Status)}
	if r.Request != nil {
		ar := accessRequestOut(*r.Request)
		out.Request = &ar
	}
	return out, nil
}

func (h *Handlers) RemoveRole(ctx context.Context, req RemoveRoleRequestObject) (RemoveRoleResponseObject, error) {
	if err := h.S.Roles.Revoke(ctx, req.Body.UserId, string(req.Body.Role), req.Body.Reason); err != nil {
		return nil, err
	}
	return RemoveRole204Response{}, nil
}

func (h *Handlers) ListAccessRequests(ctx context.Context, req ListAccessRequestsRequestObject) (ListAccessRequestsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	status := "pending"
	if req.Params.Status != nil {
		status = string(*req.Params.Status)
	}
	page, err := h.S.Roles.Requests(ctx, status, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	out := ListAccessRequests200JSONResponse{Items: make([]AccessRequest, len(page.Items)), NextCursor: page.NextCursor}
	for i, r := range page.Items {
		out.Items[i] = accessRequestOut(r)
	}
	return out, nil
}

func (h *Handlers) DecideAccessRequest(ctx context.Context, req DecideAccessRequestRequestObject) (DecideAccessRequestResponseObject, error) {
	var note string
	if req.Body.Note != nil {
		note = *req.Body.Note
	}
	r, err := h.S.Roles.Decide(ctx, req.RequestId, req.Body.Decision == AccessDecisionInputDecisionApprove, note)
	if err != nil {
		return nil, err
	}
	return DecideAccessRequest200JSONResponse(accessRequestOut(r)), nil
}

func seconds(d interface{ Seconds() float64 }) int32 {
	return int32(min(d.Seconds(), 1<<30)) // #nosec G115 -- clamped
}

func (h *Handlers) GetSecuritySettings(ctx context.Context, _ GetSecuritySettingsRequestObject) (GetSecuritySettingsResponseObject, error) {
	s, err := h.S.Roles.Security(ctx)
	if err != nil {
		return nil, err
	}
	return GetSecuritySettings200JSONResponse{StepUpForStaff: s.StepUpForStaff, StepUpMaxAgeSeconds: seconds(s.StepUpMaxAge), PasswordPolicy: s.PasswordPolicy,
		BruteForceProtected: s.BruteForceProtected, FailureFactor: int32(min(s.FailureFactor, 1<<30)), // #nosec G115 -- clamped
		SessionIdleSeconds: seconds(s.SessionIdle), SessionMaxSeconds: seconds(s.SessionMax), AccessTokenSeconds: seconds(s.AccessTokenLifespan),
		RefreshTokenRotates: s.RefreshTokenRotates, RegistrationAllowed: s.RegistrationAllowed, StaffWithoutOtp: int32(min(s.StaffWithoutOTP, 1<<30)), // #nosec G115 -- clamped
		PendingRequests: s.PendingRequests}, nil
}
