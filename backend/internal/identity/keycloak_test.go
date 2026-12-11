package identity

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// TestKeycloakClient checks the admin API calls against a fake Keycloak:
// one client-credentials token, the right paths, and role changes sent as
// role representations.
func TestKeycloakClient(t *testing.T) {
	id := uuid.New()
	var mu sync.Mutex
	var tokens int
	var calls []string
	var put map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.URL.Path == "/auth/realms/loop/protocol/openid-connect/token" {
			_ = r.ParseForm()
			if r.Form.Get("grant_type") != "client_credentials" || r.Form.Get("client_secret") != "s3cret" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			tokens++
			_, _ = io.WriteString(w, `{"access_token":"tok","expires_in":300}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		calls = append(calls, r.Method+" "+strings.TrimPrefix(r.URL.RequestURI(), "/auth/admin/realms/loop"))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/auth/admin/realms/loop/roles/moderator/users":
			_, _ = io.WriteString(w, `[{"id":"`+id.String()+`","username":"amara","email":"a@x","enabled":true,"totp":false,"createdTimestamp":1796900000000}]`)
		case r.Method == http.MethodGet && r.URL.Path == "/auth/admin/realms/loop/roles/support":
			_, _ = io.WriteString(w, `{"id":"r1","name":"support"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/auth/admin/realms/loop/users/"+id.String():
			_, _ = io.WriteString(w, `{"id":"`+id.String()+`","username":"amara","totp":false,"requiredActions":["VERIFY_EMAIL"]}`)
		case r.Method == http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&put)
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/auth/admin/realms/loop/users":
			_, _ = io.WriteString(w, `[{"id":"`+id.String()+`","username":"amara-2"},{"id":"`+id.String()+`","username":"amara"}]`)
		case r.Method == http.MethodGet && r.URL.Path == "/auth/admin/realms/loop/users/"+uuid.Nil.String():
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer srv.Close()
	k := NewKeycloak(KeycloakConfig{URL: srv.URL + "/auth/", Realm: "loop", ClientID: "core-api-directory", ClientSecret: "s3cret"})
	ctx := context.Background()

	us, err := k.RoleMembers(ctx, "moderator")
	if err != nil || len(us) != 1 || us[0].ID != id || us[0].Username != "amara" || us[0].OTP || us[0].CreatedAt.Year() != 2026 {
		t.Fatalf("members = %+v, %v", us, err)
	}
	if u, err := k.UserByUsername(ctx, "amara"); err != nil || u.Username != "amara" {
		t.Fatalf("by username = %+v, %v", u, err)
	}
	if err := k.AddRole(ctx, id, "support"); err != nil {
		t.Fatal(err)
	}
	if err := k.RemoveRole(ctx, id, "support"); err != nil {
		t.Fatal(err)
	}
	if err := k.RequireOTP(ctx, id); err != nil {
		t.Fatal(err)
	}
	if got := put["requiredActions"]; len(got.([]any)) != 2 || got.([]any)[1] != "CONFIGURE_TOTP" {
		t.Fatalf("required actions = %v", got)
	}
	if err := k.Logout(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := k.User(ctx, uuid.Nil); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing user err = %v", err)
	}
	if tokens != 1 {
		t.Fatalf("tokens fetched = %d, want 1", tokens)
	}
	want := []string{
		"GET /roles/moderator/users?first=0&max=1000&briefRepresentation=false",
		"GET /users?exact=true&briefRepresentation=false&username=amara",
		"GET /roles/support", "POST /users/" + id.String() + "/role-mappings/realm",
		"GET /roles/support", "DELETE /users/" + id.String() + "/role-mappings/realm",
		"GET /users/" + id.String(), "PUT /users/" + id.String(),
		"POST /users/" + id.String() + "/logout",
		"GET /users/" + uuid.Nil.String(),
	}
	if strings.Join(calls, "\n") != strings.Join(want, "\n") {
		t.Fatalf("calls:\n%s", strings.Join(calls, "\n"))
	}
}
