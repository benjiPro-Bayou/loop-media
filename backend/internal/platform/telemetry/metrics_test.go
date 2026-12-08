package telemetry

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
)

func scrape(t *testing.T, m *Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rec.Body.String()
}

func TestMiddlewareLabelsByRoutePatternNotPath(t *testing.T) {
	m := New()
	r := chi.NewRouter()
	r.Use(m.Middleware)
	r.Route("/v1", func(v1 chi.Router) {
		v1.Get("/videos/{video_id}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	})
	for _, id := range []string{"a", "b", "c"} {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/videos/"+id, nil))
	}
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/nope", nil))

	out := scrape(t, m)
	if !strings.Contains(out, `loop_http_requests_total{code="418",method="GET",route="/v1/videos/{video_id}"} 3`) {
		t.Fatalf("route pattern series missing:\n%s", out)
	}
	if strings.Contains(out, "/v1/videos/a") {
		t.Fatal("raw path used as a label")
	}
	if !strings.Contains(out, `route="unmatched"`) && !strings.Contains(out, `route="/*"`) {
		t.Fatalf("unmatched request not labelled:\n%s", out)
	}
	if !strings.Contains(out, "loop_http_request_duration_seconds_bucket") {
		t.Fatal("no latency histogram")
	}
}

func TestWatchExportsValueAndKeepsLastOnError(t *testing.T) {
	m := New()
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	done := make(chan struct{})
	go func() {
		m.Watch(ctx, Check{Name: "thing", Help: "test", Every: 10 * time.Millisecond, Run: func(context.Context) (float64, error) {
			calls++
			if calls > 1 {
				return 0, errors.New("down")
			}
			return 7, nil
		}})
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	out := scrape(t, m)
	cancel()
	<-done
	if !strings.Contains(out, "loop_thing 7") {
		t.Fatalf("gauge lost its last good value:\n%s", out)
	}
	if !strings.Contains(out, "loop_thing_last_success_timestamp_seconds") {
		t.Fatal("no last-success timestamp")
	}
}
