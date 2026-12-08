package integration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

var docsPaths = []string{"/docs/", "/docs/swagger-ui-bundle.js", "/openapi/v1.json"}

// Swagger UI and the spec are staff only: a staff (or admin) role and an
// MFA login.
func TestDocsAreStaffOnly(t *testing.T) {
	plain := newUser(t)
	staffNoMFA := newUser(t, withRoles(authz.RoleStaff))
	financeMFA := newUser(t, withRoles(authz.RoleFinance), withMFA(time.Minute))
	for _, p := range docsPaths {
		t.Run(p, func(t *testing.T) {
			r := do(t, req{method: http.MethodGet, path: p})
			expect(t, r, http.StatusUnauthorized)
			r.problem(t)
			for name, u := range map[string]*user{"plain": &plain, "staff without MFA": &staffNoMFA, "finance": &financeMFA} {
				r := do(t, req{method: http.MethodGet, path: p, as: u})
				if r.Status != http.StatusForbidden {
					t.Fatalf("%s: status %d, want 403", name, r.Status)
				}
				r.problem(t)
			}
		})
	}
}

func TestDocsServeSwaggerUIAndSpec(t *testing.T) {
	for _, role := range []string{authz.RoleStaff, authz.RoleAdmin} {
		u := newUser(t, withRoles(role), withMFA(time.Hour))

		page := do(t, req{method: http.MethodGet, path: "/docs/", as: &u})
		expect(t, page, http.StatusOK)
		if !strings.Contains(string(page.Body), "swagger-ui-bundle.js") {
			t.Fatalf("docs page does not load Swagger UI: %s", page.Body)
		}
		csp := page.Header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "unsafe-inline") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Fatalf("docs CSP %q", csp)
		}
		for _, h := range []string{"X-Content-Type-Options", "Strict-Transport-Security", "Referrer-Policy", "X-Request-ID"} {
			if page.Header.Get(h) == "" {
				t.Fatalf("docs page is missing %s", h)
			}
		}

		js := do(t, req{method: http.MethodGet, path: "/docs/init.js", as: &u})
		expect(t, js, http.StatusOK)
		if !strings.Contains(string(js.Body), "../openapi/v1.json") {
			t.Fatalf("init.js does not point at the spec")
		}

		spec := do(t, req{method: http.MethodGet, path: "/openapi/v1.json", as: &u})
		expect(t, spec, http.StatusOK)
		if ct := spec.Header.Get("Content-Type"); ct != "application/json" {
			t.Fatalf("spec content type %q", ct)
		}
		var doc struct {
			OpenAPI string                    `json:"openapi"`
			Info    struct{ Version string }  `json:"info"`
			Paths   map[string]map[string]any `json:"paths"`
		}
		if err := json.Unmarshal(spec.Body, &doc); err != nil {
			t.Fatal(err)
		}
		if doc.OpenAPI != "3.1.0" || doc.Info.Version == "" || len(doc.Paths) == 0 {
			t.Fatalf("spec: openapi %q, version %q, %d paths", doc.OpenAPI, doc.Info.Version, len(doc.Paths))
		}
	}
}
