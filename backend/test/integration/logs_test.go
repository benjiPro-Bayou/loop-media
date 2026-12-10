package integration

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// fakeLoki answers Loki's query API with one fixed stream and keeps the
// queries it was sent.
type fakeLoki struct {
	mu      sync.Mutex
	queries []url.Values
}

func (f *fakeLoki) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.queries = append(f.queries, r.URL.Query())
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/loki/api/v1/label/service/values":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": []string{"media-worker", "core-api"}})
		case r.URL.Path == "/loki/api/v1/query_range" && strings.HasPrefix(r.URL.Query().Get("query"), "sum("):
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "matrix",
				"result": []any{map[string]any{"metric": map[string]string{}, "values": [][]any{{1796900000.0, "2"}, {1796900060.0, "1"}}}}}})
		case r.URL.Path == "/loki/api/v1/query_range":
			ns, _ := strconv.ParseInt(r.URL.Query().Get("end"), 10, 64)
			ns -= 1000
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "streams",
				"result": []any{map[string]any{"stream": map[string]string{"service": "core-api"}, "values": [][]string{
					{itoa(ns), `{"time":"2026-12-10T10:00:00Z","level":"ERROR","msg":"unhandled error","request_id":"req_abc123"}`},
					{itoa(ns - 1000), `plain line WARN disk`},
				}}}}})
		default:
			http.NotFound(w, r)
		}
	})
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func (f *fakeLoki) last() url.Values {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.queries) - 1; i >= 0; i-- {
		if q := f.queries[i].Get("query"); q != "" && !strings.HasPrefix(q, "sum(") {
			return f.queries[i]
		}
	}
	return nil
}

func TestLogsSearch(t *testing.T) {
	adm := newUser(t, withRoles(authz.RoleAdmin), withMFA(time.Minute))
	mod := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	expect(t, do(t, req{method: "GET", path: "/v1/admin/logs", as: &mod}), 403)

	page := liveCall[api.LogPage](t, req{method: "GET", path: "/v1/admin/logs?service=core-api&service=media-worker&level=error&contains=" +
		url.QueryEscape(`say "hi" | x`) + "&excludes=%2Fhealthz&limit=1", as: &adm}, 200)
	if len(page.Items) != 1 || page.Items[0].Level != "error" || page.Items[0].Message != "unhandled error" || page.Items[0].TraceId != "req_abc123" {
		t.Fatalf("items = %+v", page.Items)
	}
	if page.Total != 3 || len(page.Volume) != 2 || page.NextCursor == nil {
		t.Fatalf("page = %+v", page)
	}
	want := `{service=~"core-api|media-worker"} |= "say \"hi\" | x" != "/healthz" | json lvl="level" | lvl=~"(?i)error.*"`
	if got := loki.last().Get("query"); got != want {
		t.Fatalf("query = %s\nwant    %s", got, want)
	}

	// The next page ends at the oldest line returned.
	firstEnd := loki.last().Get("end")
	liveCall[api.LogPage](t, req{method: "GET", path: "/v1/admin/logs?limit=1&cursor=" + *page.NextCursor, as: &adm}, 200)
	if end := loki.last().Get("end"); len(end) != len(firstEnd) || end >= firstEnd {
		t.Fatalf("next page end = %s, first page end = %s", end, firstEnd)
	}

	// Validation: no raw LogQL gets through.
	expect(t, do(t, req{method: "GET", path: "/v1/admin/logs?service=" + url.QueryEscape(`x"}`), as: &adm}), 400)
	expect(t, do(t, req{method: "GET", path: "/v1/admin/logs?start=2026-12-01T00:00:00Z&end=2026-12-03T00:00:00Z", as: &adm}), 422)

	svc := liveCall[api.LogServices](t, req{method: "GET", path: "/v1/admin/logs/services", as: &adm}, 200)
	if strings.Join(svc.Items, ",") != "core-api,media-worker" {
		t.Fatalf("services = %v", svc.Items)
	}
}
