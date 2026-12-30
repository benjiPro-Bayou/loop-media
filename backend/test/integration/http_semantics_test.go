package integration

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// A path the contract defines, called with a method it does not define,
// is 405 with Allow listing exactly the contract's methods. Literal paths
// win over templated ones (/videos/uploads is not /videos/{video_id}).
func TestUndeclaredMethodIs405WithAllow(t *testing.T) {
	u := newUser(t)
	cases := []struct{ method, path, allow string }{
		{http.MethodDelete, "/v1/users/me", "GET, PATCH"},
		{http.MethodOptions, "/v1/videos/uploads", "POST"},
		{"TRACE", "/v1/videos/" + uuid.NewString(), "DELETE, GET, PATCH"},
		{http.MethodPut, "/v1/videos/" + uuid.NewString() + "/comments", "GET, POST"},
	}
	for _, c := range cases {
		r := do(t, req{method: c.method, path: c.path, as: &u})
		expect(t, r, http.StatusMethodNotAllowed)
		if got := r.Header.Get("Allow"); got != c.allow {
			t.Errorf("%s %s: Allow %q, want %q", c.method, c.path, got, c.allow)
		}
		r.problem(t)
	}
	expect(t, do(t, req{method: http.MethodGet, path: "/v1/nope", as: &u}), http.StatusNotFound)
}

// Whole numbers written as 8.0 are integers; NUL in strings is refused.
func TestJSONNormalisation(t *testing.T) {
	u := newUser(t)
	r := do(t, req{method: http.MethodPost, path: "/v1/videos/uploads", as: &u, idem: uuid.NewString(),
		body: map[string]any{"content_type": "video/mp4", "size_bytes": 1024.0}})
	// encoding/json writes 1024.0 as 1024, so send the raw form too.
	expect(t, r, http.StatusCreated)
	expect(t, do(t, req{method: http.MethodPost, path: "/v1/videos/uploads", as: &u, idem: uuid.NewString(),
		raw: `{"content_type":"video/mp4","size_bytes":2048.0}`}), http.StatusCreated)
	nul := do(t, req{method: http.MethodPost, path: "/v1/videos/uploads", as: &u, idem: uuid.NewString(),
		raw: `{"content_type":"video/mp4","size_bytes":10,"caption":"a\u0000b"}`})
	expect(t, nul, http.StatusBadRequest)
	nul.problem(t)
}

// Above the environment's upload limit (100 MiB in tests) but within the
// contract's 2 GiB ceiling is a business-rule refusal: 422.
func TestUploadAboveEnvironmentLimitIs422(t *testing.T) {
	u := newUser(t)
	r := do(t, req{method: http.MethodPost, path: "/v1/videos/uploads", as: &u, idem: uuid.NewString(),
		body: map[string]any{"content_type": "video/mp4", "size_bytes": 200 << 20}})
	expect(t, r, http.StatusUnprocessableEntity)
	if p := r.problem(t); p.Type != "https://loop.example/problems/upload-too-large" {
		t.Fatalf("problem type %q", p.Type)
	}
}
