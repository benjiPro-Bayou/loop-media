// Package apidocs serves Swagger UI and the versioned OpenAPI file. Both
// are staff only: the caller needs a staff role and an MFA login. Assets
// are embedded (no CDN), so the page works on premises and under a strict
// Content-Security-Policy.
package apidocs

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/go-chi/chi/v5"
	"gopkg.in/yaml.v3"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

//go:embed assets
var assets embed.FS

// CSP for the docs page only: scripts, styles and the spec from this host.
const docsCSP = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

// Policy says who may read the docs.
type Policy struct {
	Roles []string // any one of these realm roles
	ACR   string   // required authentication context (MFA)
}

// Allow returns a problem unless p may read the docs.
func (pol Policy) Allow(p authz.Principal) error {
	ok := false
	for _, r := range pol.Roles {
		ok = ok || p.HasRole(r)
	}
	if !ok {
		return httpx.Forbidden("API docs are for staff")
	}
	if p.ACR != pol.ACR {
		return httpx.Forbidden("API docs need an MFA login")
	}
	return nil
}

// Mount adds /docs/ and /openapi/v1.json to r. specYAML is the OpenAPI
// 3.1 source; it is served as JSON exactly as written.
func Mount(r chi.Router, specYAML []byte, verifier authz.Verifier, pol Policy) error {
	specJSON, err := toJSON(specYAML)
	if err != nil {
		return fmt.Errorf("apidocs: spec: %w", err)
	}
	static, err := fs.Sub(assets, "assets")
	if err != nil {
		return err
	}
	files := http.FileServer(http.FS(static))

	r.Group(func(g chi.Router) {
		g.Use(authz.Middleware(verifier), func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				p, err := authz.FromContext(req.Context())
				if err == nil {
					err = pol.Allow(p)
				}
				if err != nil {
					httpx.WriteProblem(w, req, err)
					return
				}
				next.ServeHTTP(w, req)
			})
		})
		g.Get("/openapi/v1.json", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(specJSON)
		})
		g.Get("/docs", func(w http.ResponseWriter, req *http.Request) {
			http.Redirect(w, req, "/docs/", http.StatusMovedPermanently)
		})
		g.Get("/docs/*", func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Content-Security-Policy", docsCSP)
			http.StripPrefix("/docs", files).ServeHTTP(w, req)
		})
	})
	return nil
}

func toJSON(y []byte) ([]byte, error) {
	var v any
	if err := yaml.Unmarshal(y, &v); err != nil {
		return nil, err
	}
	return json.Marshal(v)
}
