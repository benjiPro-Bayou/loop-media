package authz

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestStandingMiddleware(t *testing.T) {
	user := uuid.New()
	standings := map[string]Standing{"": {}, "restricted": {Status: StandingRestricted, Reason: "Spam"},
		"suspended": {Status: StandingSuspended, Reason: "Spam"}, "banned": {Status: StandingBanned, Reason: "Fraud"}}
	for name, st := range standings {
		lookup := func(context.Context, uuid.UUID) (Standing, error) { return st, nil }
		var seen Standing
		h := StandingMiddleware(lookup, func(r *http.Request) bool { return r.URL.Path == "/v1/users/me" })(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				seen = StandingFrom(r.Context())
				if err := RequireNotRestricted(r.Context()); err != nil {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				w.WriteHeader(http.StatusNoContent)
			}))
		for path, want := range map[string]int{"/v1/feed": 204, "/v1/users/me": 204} {
			if name != "" {
				want = http.StatusForbidden // restricted: refused by the service; suspended/banned: by the middleware
			}
			rec := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, path, nil).WithContext(WithPrincipal(context.Background(), Principal{UserID: user}))
			h.ServeHTTP(rec, r)
			if rec.Code != want {
				t.Errorf("%q %s: status %d, want %d", name, path, rec.Code, want)
			}
		}
		if seen.Status != st.Status && name != "suspended" && name != "banned" {
			t.Errorf("%q: handler saw %+v", name, seen)
		}
	}
	// Allowed routes reach the handler for a suspended account.
	reached := false
	h := StandingMiddleware(func(context.Context, uuid.UUID) (Standing, error) { return Standing{Status: StandingSuspended}, nil },
		func(*http.Request) bool { return true })(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/support/tickets", nil).WithContext(WithPrincipal(context.Background(), Principal{UserID: user})))
	if !reached {
		t.Error("allowed route was refused")
	}
	// Lookup failures are not swallowed.
	rec := httptest.NewRecorder()
	StandingMiddleware(func(context.Context, uuid.UUID) (Standing, error) { return Standing{}, errors.New("db down") }, func(*http.Request) bool { return false })(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("reached handler") })).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/feed", nil).WithContext(WithPrincipal(context.Background(), Principal{UserID: user})))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("lookup failure: status %d", rec.Code)
	}
}
