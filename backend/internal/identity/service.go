package identity

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/benjipro-bayou/loop-media/backend/internal/audit"
	"github.com/benjipro-bayou/loop-media/backend/internal/identity/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/db"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// StaffRoles are the realm roles this screen manages, in display order.
var StaffRoles = []string{authz.RoleAdmin, authz.RoleModerator, authz.RoleSupport, authz.RoleFinance, authz.RoleAds, authz.RoleStaff}

// Sensitive roles need a second administrator to approve a grant.
func Sensitive(role string) bool { return role == authz.RoleAdmin || role == authz.RoleFinance }

// Level is how much of a permission a role has.
type Level string

// Levels.
const (
	Full   Level = "full"
	Scoped Level = "scoped" // with a limit, explained in the permission's note
	None   Level = "none"
)

// Permission is one row of the matrix.
type Permission struct {
	Key, Label, Note string
}

// RoleInfo is one column of the matrix.
type RoleInfo struct {
	Role, Description string
	Sensitive         bool
	Members           int
	Levels            map[string]Level
}

// Matrix is what each role can do, as the API enforces it.
type Matrix struct {
	Permissions []Permission
	Roles       []RoleInfo
}

// The matrix mirrors the role checks in the service layer. It is fixed in
// code: changing what a role can do is a code change, reviewed like any
// other (ADR 0026, OQ-RO1).
var permissions = []Permission{
	{"reports", "Review reports and the queue", ""},
	{"content", "Remove and restore videos", ""},
	{"accounts", "Warn, suspend and ban accounts", ""},
	{"appeals", "Decide appeals", ""},
	{"rules", "Rules and filters", ""},
	{"live", "Moderate live streams", ""},
	{"tickets", "Answer support tickets", ""},
	{"ads", "Review advertisers and campaigns", ""},
	{"payouts", "Review and approve payouts", "Maker-checker: nobody approves their own request."},
	{"connectors", "Manage connectors", ""},
	{"audit", "Read the audit log", ""},
	{"logs", "Search service logs", ""},
	{"roles", "Grant and remove staff roles", "Admin and finance grants need a second admin."},
	{"docs", "Read the API docs", ""},
}

var roleLevels = map[string]map[string]Level{
	authz.RoleAdmin:     {"connectors": Full, "audit": Full, "logs": Full, "roles": Scoped},
	authz.RoleModerator: {"reports": Full, "content": Full, "accounts": Full, "appeals": Full, "rules": Full, "live": Full},
	authz.RoleSupport:   {"tickets": Full},
	authz.RoleFinance:   {"payouts": Scoped},
	authz.RoleAds:       {"ads": Full},
	authz.RoleStaff:     {"docs": Full},
}

var roleDescriptions = map[string]string{
	authz.RoleAdmin:     "Platform settings, connectors, audit, logs and staff access.",
	authz.RoleModerator: "Trust & safety: reports, content, accounts, appeals, rules, live.",
	authz.RoleSupport:   "Help desk agents.",
	authz.RoleFinance:   "Payouts and the ledger.",
	authz.RoleAds:       "Ads operations in the business portal.",
	authz.RoleStaff:     "Every employee. Grants only the API docs by itself.",
}

// Member is a staff user with the staff roles they hold.
type Member struct {
	StaffUser
	Roles []string
}

// AccessRequest is a pending or decided grant of a sensitive role.
type AccessRequest = store.IdentityAccessRequest

// GrantResult says whether a grant was applied or is waiting for a second
// administrator.
type GrantResult struct {
	Status  string // granted | pending
	Request *AccessRequest
}

// SecurityInfo is the SSO & security tab.
type SecurityInfo struct {
	Security
	StepUpMaxAge    time.Duration
	StaffWithoutOTP int
	PendingRequests int64
}

// Service is the admin API for staff roles. Every method needs the admin
// role and step-up MFA.
type Service interface {
	Matrix(ctx context.Context) (Matrix, error)
	Staff(ctx context.Context, query, role string, after *httpx.Cursor, limit int) (httpx.Page[Member], error)
	Grant(ctx context.Context, username, role, reason string) (GrantResult, error)
	Revoke(ctx context.Context, userID uuid.UUID, role, reason string) error
	Requests(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[AccessRequest], error)
	Decide(ctx context.Context, id uuid.UUID, approve bool, note string) (AccessRequest, error)
	Security(ctx context.Context) (SecurityInfo, error)
}

// New returns the service. A nil directory means roles are not configured:
// every call answers 503.
func New(pool *pgxpool.Pool, dir Directory, stepUp authz.StepUpPolicy) Service {
	return &service{pool: pool, q: store.New(pool), dir: dir, stepUp: stepUp}
}

type service struct {
	pool   *pgxpool.Pool
	q      *store.Queries
	dir    Directory
	stepUp authz.StepUpPolicy
}

var errOff = httpx.Unavailable("directory-off", "Staff directory not configured", "core-api has no Keycloak admin client configured (LOOP_KEYCLOAK_ADMIN_URL).")

func (s *service) authorize(ctx context.Context) (authz.Principal, error) {
	p, err := authz.RequireRole(ctx, authz.RoleAdmin)
	if err != nil {
		return p, err
	}
	if err := s.stepUp.Check(p); err != nil {
		return p, err
	}
	if s.dir == nil {
		return p, errOff
	}
	return p, nil
}

// members reads every staff role's members and merges them by user.
func (s *service) members(ctx context.Context) ([]Member, map[string]int, error) {
	byID := map[uuid.UUID]*Member{}
	counts := map[string]int{}
	for _, role := range StaffRoles {
		us, err := s.dir.RoleMembers(ctx, role)
		if err != nil {
			return nil, nil, err
		}
		counts[role] = len(us)
		for _, u := range us {
			m, ok := byID[u.ID]
			if !ok {
				m = &Member{StaffUser: u}
				byID[u.ID] = m
			}
			m.Roles = append(m.Roles, role)
		}
	}
	out := make([]Member, 0, len(byID))
	for _, m := range byID {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return strings.Compare(out[i].ID.String(), out[j].ID.String()) > 0
	})
	return out, counts, nil
}

func (s *service) Matrix(ctx context.Context) (Matrix, error) {
	if _, err := s.authorize(ctx); err != nil {
		return Matrix{}, err
	}
	_, counts, err := s.members(ctx)
	if err != nil {
		return Matrix{}, err
	}
	m := Matrix{Permissions: permissions}
	for _, role := range StaffRoles {
		lv := map[string]Level{}
		for _, p := range permissions {
			lv[p.Key] = None
			if l, ok := roleLevels[role][p.Key]; ok {
				lv[p.Key] = l
			}
		}
		m.Roles = append(m.Roles, RoleInfo{Role: role, Description: roleDescriptions[role], Sensitive: Sensitive(role), Members: counts[role], Levels: lv})
	}
	return m, nil
}

func (s *service) Staff(ctx context.Context, query, role string, after *httpx.Cursor, limit int) (httpx.Page[Member], error) {
	if _, err := s.authorize(ctx); err != nil {
		return httpx.Page[Member]{}, err
	}
	all, _, err := s.members(ctx)
	if err != nil {
		return httpx.Page[Member]{}, err
	}
	query = strings.ToLower(strings.TrimSpace(query))
	var rows []Member
	for _, m := range all {
		if role != "" && !slices.Contains(m.Roles, role) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(m.Username), query) && !strings.Contains(strings.ToLower(m.Email), query) {
			continue
		}
		if after != nil && !(m.CreatedAt.Before(after.At) || (m.CreatedAt.Equal(after.At) && strings.Compare(m.ID.String(), after.ID.String()) < 0)) {
			continue
		}
		rows = append(rows, m)
		if len(rows) > limit {
			break
		}
	}
	return httpx.BuildPage(rows, limit, func(m Member) httpx.Cursor { return httpx.Cursor{At: m.CreatedAt, ID: m.ID} }), nil
}

func checkReason(field, v string, required bool) (string, error) {
	v = strings.TrimSpace(v)
	n := utf8.RuneCountInString(v)
	if (required && n == 0) || n > 200 {
		return v, httpx.Validation("", httpx.FieldError{Field: field, Message: "must be 1 to 200 characters"})
	}
	return v, nil
}

func checkRole(role string) error {
	if !slices.Contains(StaffRoles, role) {
		return httpx.Validation("", httpx.FieldError{Field: "role", Message: "is not a staff role"})
	}
	return nil
}

// apply adds role to u in Keycloak and records it, in one transaction so
// that a failed Keycloak call leaves no audit row behind.
func (s *service) apply(ctx context.Context, tx pgx.Tx, actor uuid.UUID, u StaffUser, role string, details map[string]any) error {
	if err := s.dir.AddRole(ctx, u.ID, role); err != nil {
		return err
	}
	// Staff sign in with OTP: a new staff member without an OTP app must
	// enrol one at their next sign-in.
	if err := s.dir.RequireOTP(ctx, u.ID); err != nil {
		return err
	}
	details["role"], details["username"] = role, u.Username
	return audit.Record(ctx, tx, audit.Entry{ActorID: actor, Action: "role.granted", SubjectType: "user", SubjectID: u.ID, Details: details})
}

func (s *service) Grant(ctx context.Context, username, role, reason string) (GrantResult, error) {
	p, err := s.authorize(ctx)
	if err != nil {
		return GrantResult{}, err
	}
	if err := checkRole(role); err != nil {
		return GrantResult{}, err
	}
	if reason, err = checkReason("reason", reason, true); err != nil {
		return GrantResult{}, err
	}
	u, err := s.dir.UserByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return GrantResult{}, err
	}
	if u.ID == p.UserID {
		return GrantResult{}, httpx.Unprocessable("self-grant", "Cannot change your own roles", "Ask another administrator to change your roles.")
	}
	held, err := s.dir.UserRoles(ctx, u.ID)
	if err != nil {
		return GrantResult{}, err
	}
	if slices.Contains(held, role) {
		return GrantResult{}, httpx.Unprocessable("role-held", "Role already held", u.Username+" already has the "+role+" role.")
	}
	if Sensitive(role) {
		var req AccessRequest
		err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
			rows, err := s.q.WithTx(tx).InsertAccessRequest(ctx, store.InsertAccessRequestParams{ID: uuid.New(), UserID: u.ID, Username: u.Username, Role: role, Reason: reason, RequestedBy: p.UserID})
			if err != nil {
				return err
			}
			if len(rows) == 0 {
				return httpx.Unprocessable("request-pending", "Request already pending", "A request for this role is already waiting for a second administrator.")
			}
			req = rows[0]
			return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "role.requested", SubjectType: "user", SubjectID: u.ID,
				Details: map[string]any{"role": role, "username": u.Username, "request_id": req.ID}})
		})
		if err != nil {
			return GrantResult{}, err
		}
		return GrantResult{Status: "pending", Request: &req}, nil
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		return s.apply(ctx, tx, p.UserID, u, role, map[string]any{"reason": reason})
	})
	if err != nil {
		return GrantResult{}, err
	}
	return GrantResult{Status: "granted"}, nil
}

func (s *service) Revoke(ctx context.Context, userID uuid.UUID, role, reason string) error {
	p, err := s.authorize(ctx)
	if err != nil {
		return err
	}
	if err := checkRole(role); err != nil {
		return err
	}
	if reason, err = checkReason("reason", reason, true); err != nil {
		return err
	}
	if userID == p.UserID {
		return httpx.Unprocessable("self-grant", "Cannot change your own roles", "Ask another administrator to change your roles.")
	}
	u, err := s.dir.User(ctx, userID)
	if err != nil {
		return err
	}
	held, err := s.dir.UserRoles(ctx, userID)
	if err != nil {
		return err
	}
	if !slices.Contains(held, role) {
		return httpx.Unprocessable("role-not-held", "Role not held", u.Username+" does not have the "+role+" role.")
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.dir.RemoveRole(ctx, userID, role); err != nil {
			return err
		}
		// Ending the sessions stops refresh: the role is gone from new
		// tokens at once and from old ones within their lifetime.
		if err := s.dir.Logout(ctx, userID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "role.revoked", SubjectType: "user", SubjectID: userID,
			Details: map[string]any{"role": role, "username": u.Username, "reason": reason}})
	})
}

func (s *service) Requests(ctx context.Context, status string, after *httpx.Cursor, limit int) (httpx.Page[AccessRequest], error) {
	if _, err := s.authorize(ctx); err != nil {
		return httpx.Page[AccessRequest]{}, err
	}
	arg := store.ListAccessRequestsParams{Status: status, RowLimit: httpx.RowLimit(limit)}
	if after != nil {
		arg.AfterAt, arg.AfterID = &after.At, uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.q.ListAccessRequests(ctx, arg)
	if err != nil {
		return httpx.Page[AccessRequest]{}, err
	}
	return httpx.BuildPage(rows, limit, func(r AccessRequest) httpx.Cursor { return httpx.Cursor{At: r.CreatedAt, ID: r.ID} }), nil
}

func (s *service) Decide(ctx context.Context, id uuid.UUID, approve bool, note string) (AccessRequest, error) {
	p, err := s.authorize(ctx)
	if err != nil {
		return AccessRequest{}, err
	}
	if note, err = checkReason("note", note, false); err != nil {
		return AccessRequest{}, err
	}
	var out AccessRequest
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		req, err := q.GetAccessRequestForUpdate(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NotFound("access request not found")
		}
		if err != nil {
			return err
		}
		if req.Status != "pending" {
			return httpx.Unprocessable("request-decided", "Request already decided", "This request was already "+req.Status+".")
		}
		if approve && (req.RequestedBy == p.UserID || req.UserID == p.UserID) {
			return httpx.Unprocessable("second-admin", "Needs a second administrator", "The administrator who asked, and the person the role is for, cannot approve it.")
		}
		status := "rejected"
		if approve {
			status = "approved"
		}
		out, err = q.DecideAccessRequest(ctx, store.DecideAccessRequestParams{ID: id, Status: status, DecidedBy: uuid.NullUUID{UUID: p.UserID, Valid: true}, DecisionNote: note})
		if err != nil {
			return err
		}
		if !approve {
			return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "role.request_rejected", SubjectType: "user", SubjectID: req.UserID,
				Details: map[string]any{"role": req.Role, "username": req.Username, "request_id": req.ID}})
		}
		u, err := s.dir.User(ctx, req.UserID)
		if err != nil {
			return err
		}
		held, err := s.dir.UserRoles(ctx, req.UserID)
		if err != nil {
			return err
		}
		if slices.Contains(held, req.Role) {
			return audit.Record(ctx, tx, audit.Entry{ActorID: p.UserID, Action: "role.granted", SubjectType: "user", SubjectID: u.ID,
				Details: map[string]any{"role": req.Role, "username": u.Username, "request_id": req.ID, "requested_by": req.RequestedBy, "already_held": true}})
		}
		return s.apply(ctx, tx, p.UserID, u, req.Role, map[string]any{"request_id": req.ID, "requested_by": req.RequestedBy, "reason": req.Reason})
	})
	return out, err
}

func (s *service) Security(ctx context.Context) (SecurityInfo, error) {
	if _, err := s.authorize(ctx); err != nil {
		return SecurityInfo{}, err
	}
	sec, err := s.dir.Security(ctx)
	if err != nil {
		return SecurityInfo{}, err
	}
	all, _, err := s.members(ctx)
	if err != nil {
		return SecurityInfo{}, err
	}
	out := SecurityInfo{Security: sec, StepUpMaxAge: s.stepUp.MaxAge}
	for _, m := range all {
		if !m.OTP {
			out.StaffWithoutOTP++
		}
	}
	if out.PendingRequests, err = s.q.CountPendingAccessRequests(ctx); err != nil {
		return SecurityInfo{}, err
	}
	return out, nil
}
