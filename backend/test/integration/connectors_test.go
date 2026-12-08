package integration

import (
	"testing"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
)

func TestConnectorsAdminOnlyAndSecretsAsVaultRefs(t *testing.T) {
	admin := newUser(t, withRoles("admin"))
	plain := newUser(t)
	name := "Bank " + uuid.NewString()[:8]

	expect(t, do(t, req{method: "GET", path: "/v1/admin/connectors", as: &plain}), 403)
	expect(t, do(t, req{method: "POST", path: "/v1/admin/connectors", as: &plain, idem: uuid.NewString(), body: map[string]any{"name": name, "kind": "bank"}}), 403)

	r := do(t, req{method: "POST", path: "/v1/admin/connectors", as: &admin, idem: uuid.NewString(), body: map[string]any{"name": name, "kind": "bank"}})
	expect(t, r, 201)
	var c api.Connector
	r.json(t, &c)
	expect(t, do(t, req{method: "POST", path: "/v1/admin/connectors", as: &admin, idem: uuid.NewString(), body: map[string]any{"name": name, "kind": "bank"}}), 409)

	versions := "/v1/admin/connectors/" + c.Id.String() + "/versions"
	good := map[string]any{
		"base_url":    "https://sandbox.bank.example/api",
		"settings":    map[string]any{"timeout_seconds": 20, "region": "eu"},
		"secret_refs": map[string]any{"oauth_client": "vault:kv/connectors/bank-a#client_secret"},
	}
	for name, body := range map[string]map[string]any{
		"secret in settings": {"base_url": "https://b.example", "settings": map[string]any{"client_secret": "abc"}, "secret_refs": map[string]any{}},
		"inline secret ref":  {"base_url": "https://b.example", "settings": map[string]any{}, "secret_refs": map[string]any{"k": "plaintext"}},
		"plain http":         {"base_url": "http://b.example", "settings": map[string]any{}, "secret_refs": map[string]any{}},
	} {
		if r := do(t, req{method: "POST", path: versions, as: &admin, idem: uuid.NewString(), body: body}); r.Status != 400 {
			t.Errorf("%s: status %d %s", name, r.Status, r.Body)
		}
	}
	for want := 1; want <= 2; want++ {
		r := do(t, req{method: "POST", path: versions, as: &admin, idem: uuid.NewString(), body: good})
		expect(t, r, 201)
		var v api.ConnectorVersion
		r.json(t, &v)
		if v.Number != want || v.State != api.ConnectorVersionStateDraft || v.CreatedBy != admin.ID {
			t.Fatalf("version = %+v", v)
		}
	}
	expect(t, do(t, req{method: "POST", path: "/v1/admin/connectors/" + uuid.NewString() + "/versions", as: &admin, idem: uuid.NewString(), body: good}), 404)

	r = do(t, req{method: "GET", path: "/v1/admin/connectors?limit=100", as: &admin})
	expect(t, r, 200)
	var page api.ConnectorPage
	r.json(t, &page)
	found := false
	for _, it := range page.Items {
		found = found || it.Id == c.Id
	}
	if !found {
		t.Fatal("created connector not listed")
	}
}
