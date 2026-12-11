package integration

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/identity"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// fakeDirectory is an in-memory Keycloak for the roles screen.
type fakeDirectory struct {
	mu        sync.Mutex
	users     map[uuid.UUID]identity.StaffUser
	roles     map[uuid.UUID][]string
	otp       map[uuid.UUID]bool // CONFIGURE_TOTP required
	loggedOut map[uuid.UUID]int
}

func newFakeDirectory() *fakeDirectory {
	return &fakeDirectory{users: map[uuid.UUID]identity.StaffUser{}, roles: map[uuid.UUID][]string{}, otp: map[uuid.UUID]bool{}, loggedOut: map[uuid.UUID]int{}}
}

// add registers u under username with roles.
func (f *fakeDirectory) add(u user, username string, roles ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.users[u.ID] = identity.StaffUser{ID: u.ID, Username: username, Email: username + "@loop.test", Enabled: true, CreatedAt: time.Now()}
	f.roles[u.ID] = roles
}

func (f *fakeDirectory) has(id uuid.UUID, role string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Contains(f.roles[id], role)
}

func (f *fakeDirectory) otpRequired(id uuid.UUID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.otp[id]
}

func (f *fakeDirectory) logouts(id uuid.UUID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.loggedOut[id]
}

func (f *fakeDirectory) RoleMembers(_ context.Context, role string) ([]identity.StaffUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []identity.StaffUser
	for id, rs := range f.roles {
		if slices.Contains(rs, role) {
			out = append(out, f.users[id])
		}
	}
	return out, nil
}

func (f *fakeDirectory) User(_ context.Context, id uuid.UUID) (identity.StaffUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[id]
	if !ok {
		return u, httpx.NotFound("user not found")
	}
	return u, nil
}

func (f *fakeDirectory) UserByUsername(_ context.Context, name string) (identity.StaffUser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.Username == name {
			return u, nil
		}
	}
	return identity.StaffUser{}, httpx.NotFound("user not found")
}

func (f *fakeDirectory) UserRoles(_ context.Context, id uuid.UUID) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.roles[id]), nil
}

func (f *fakeDirectory) AddRole(_ context.Context, id uuid.UUID, role string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.roles[id] = append(f.roles[id], role)
	return nil
}

func (f *fakeDirectory) RemoveRole(_ context.Context, id uuid.UUID, role string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.roles[id] = slices.DeleteFunc(f.roles[id], func(r string) bool { return r == role })
	return nil
}

func (f *fakeDirectory) RequireOTP(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.otp[id] = true
	return nil
}

func (f *fakeDirectory) Logout(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.loggedOut[id]++
	return nil
}

func (f *fakeDirectory) Security(context.Context) (identity.Security, error) {
	return identity.Security{StepUpForStaff: true, PasswordPolicy: "length(12)", BruteForceProtected: true, FailureFactor: 5,
		SessionIdle: 30 * time.Minute, SessionMax: 10 * time.Hour, AccessTokenLifespan: 10 * time.Minute, RefreshTokenRotates: true}, nil
}

func TestRolesAndAccess(t *testing.T) {
	sfx := uuid.NewString()[:8]
	adm := newUser(t, withRoles(authz.RoleAdmin), withMFA(time.Minute))
	adm2 := newUser(t, withRoles(authz.RoleAdmin), withMFA(time.Minute))
	stale := newUser(t, withRoles(authz.RoleAdmin), withMFA(time.Hour))
	mod := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	newbie := newUser(t)
	directory.add(adm, "adm-"+sfx, authz.RoleAdmin, authz.RoleStaff)
	directory.add(adm2, "adm2-"+sfx, authz.RoleAdmin)
	directory.add(mod, "mod-"+sfx, authz.RoleModerator)
	directory.add(newbie, "new-"+sfx)

	// Admin role and step-up only.
	expect(t, do(t, req{method: "GET", path: "/v1/admin/roles", as: &mod}), 403)
	expect(t, do(t, req{method: "GET", path: "/v1/admin/roles", as: &stale}), 403)

	m := liveCall[api.RoleMatrix](t, req{method: "GET", path: "/v1/admin/roles", as: &adm}, 200)
	if len(m.Roles) != 6 || m.Roles[0].Role != api.Admin || !m.Roles[0].Sensitive || m.Roles[0].Members < 2 || m.Roles[1].Levels["rules"] != api.Full {
		t.Fatalf("matrix = %+v", m.Roles[:2])
	}

	page := liveCall[api.StaffPage](t, req{method: "GET", path: "/v1/admin/staff?q=" + sfx + "&limit=2", as: &adm}, 200)
	if len(page.Items) != 2 || page.NextCursor == nil {
		t.Fatalf("staff page 1 = %+v", page)
	}
	page2 := liveCall[api.StaffPage](t, req{method: "GET", path: "/v1/admin/staff?q=" + sfx + "&cursor=" + *page.NextCursor, as: &adm}, 200)
	if len(page2.Items) != 1 || page2.NextCursor != nil {
		t.Fatalf("staff page 2 = %+v", page2)
	}
	mods := liveCall[api.StaffPage](t, req{method: "GET", path: "/v1/admin/staff?q=" + sfx + "&role=moderator", as: &adm}, 200)
	if len(mods.Items) != 1 || mods.Items[0].Id != mod.ID {
		t.Fatalf("moderators = %+v", mods)
	}

	// A plain role is granted at once and requires OTP enrolment.
	g := liveCall[api.RoleGrantResult](t, req{method: "POST", path: "/v1/admin/role-grants", as: &adm, idem: uuid.NewString(),
		body: map[string]any{"username": "new-" + sfx, "role": "support", "reason": "Joins the help desk"}}, 200)
	if g.Status != api.RoleGrantResultStatusGranted || g.Request != nil || !directory.has(newbie.ID, "support") || !directory.otpRequired(newbie.ID) {
		t.Fatalf("grant = %+v", g)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/admin/role-grants", as: &adm, idem: uuid.NewString(),
		body: map[string]any{"username": "new-" + sfx, "role": "support", "reason": "again"}}), 422)
	expect(t, do(t, req{method: "POST", path: "/v1/admin/role-grants", as: &adm, idem: uuid.NewString(),
		body: map[string]any{"username": "adm-" + sfx, "role": "finance", "reason": "me"}}), 422)
	expect(t, do(t, req{method: "POST", path: "/v1/admin/role-grants", as: &adm, idem: uuid.NewString(),
		body: map[string]any{"username": "nobody-" + sfx, "role": "ads", "reason": "x"}}), 404)

	// A sensitive role waits for a second admin.
	g = liveCall[api.RoleGrantResult](t, req{method: "POST", path: "/v1/admin/role-grants", as: &adm, idem: uuid.NewString(),
		body: map[string]any{"username": "new-" + sfx, "role": "finance", "reason": "Covers payouts"}}, 200)
	if g.Status != api.RoleGrantResultStatusPending || g.Request == nil || directory.has(newbie.ID, "finance") {
		t.Fatalf("sensitive grant = %+v", g)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/admin/role-grants", as: &adm2, idem: uuid.NewString(),
		body: map[string]any{"username": "new-" + sfx, "role": "finance", "reason": "dup"}}), 422)
	reqs := liveCall[api.AccessRequestPage](t, req{method: "GET", path: "/v1/admin/access-requests", as: &adm}, 200)
	if !slices.ContainsFunc(reqs.Items, func(r api.AccessRequest) bool { return r.Id == g.Request.Id }) {
		t.Fatalf("pending list misses %s", g.Request.Id)
	}
	decide := "/v1/admin/access-requests/" + g.Request.Id.String() + "/decision"
	expect(t, do(t, req{method: "POST", path: decide, as: &adm, body: map[string]any{"decision": "approve"}}), 422)
	d := liveCall[api.AccessRequest](t, req{method: "POST", path: decide, as: &adm2, body: map[string]any{"decision": "approve", "note": "ok"}}, 200)
	if d.Status != api.AccessRequestStatusApproved || d.DecidedBy == nil || *d.DecidedBy != adm2.ID || !directory.has(newbie.ID, "finance") {
		t.Fatalf("decided = %+v", d)
	}
	expect(t, do(t, req{method: "POST", path: decide, as: &adm2, body: map[string]any{"decision": "reject"}}), 422)
	approved := liveCall[api.AccessRequestPage](t, req{method: "GET", path: "/v1/admin/access-requests?status=approved&limit=1", as: &adm}, 200)
	if len(approved.Items) != 1 {
		t.Fatalf("approved = %+v", approved)
	}

	// Removal signs the user out; nobody removes their own role.
	expect(t, do(t, req{method: "POST", path: "/v1/admin/role-removals", as: &adm, body: map[string]any{"user_id": adm.ID, "role": "admin", "reason": "me"}}), 422)
	expect(t, do(t, req{method: "POST", path: "/v1/admin/role-removals", as: &adm, body: map[string]any{"user_id": newbie.ID, "role": "ads", "reason": "x"}}), 422)
	expect(t, do(t, req{method: "POST", path: "/v1/admin/role-removals", as: &adm, body: map[string]any{"user_id": newbie.ID, "role": "support", "reason": "Left the team"}}), 204)
	if directory.has(newbie.ID, "support") || directory.logouts(newbie.ID) != 1 {
		t.Fatal("support role not removed or no logout")
	}

	sec := liveCall[api.SecuritySettings](t, req{method: "GET", path: "/v1/admin/security", as: &adm}, 200)
	if !sec.StepUpForStaff || sec.StepUpMaxAgeSeconds <= 0 || sec.AccessTokenSeconds != 600 || sec.StaffWithoutOtp < 1 {
		t.Fatalf("security = %+v", sec)
	}

	var actions []string
	for _, r := range auditFor(t, "user", newbie.ID) {
		actions = append(actions, r.Action)
	}
	if !slices.Equal(actions, []string{"role.granted", "role.requested", "role.granted", "role.revoked"}) {
		t.Fatalf("audit = %v", actions)
	}
}
