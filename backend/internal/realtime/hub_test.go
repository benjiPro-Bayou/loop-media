package realtime

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/telemetry"
)

// serve runs one stream for user behind a server whose WriteTimeout is
// shorter than the stream, as in core-api.
func serve(t *testing.T, h *Hub, user uuid.UUID, until time.Time) *bufio.Scanner {
	t.Helper()
	// The same middleware core-api wraps every response in: their
	// writers must let the stream lift the write deadline and flush.
	srv := httptest.NewUnstartedServer(telemetry.TraceMiddleware(telemetry.New().Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := h.Open(user)
		if err != nil {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_ = c.Serve(r.Context(), w, until)
	}))))
	srv.Config.WriteTimeout = 300 * time.Millisecond
	srv.Start()
	t.Cleanup(srv.Close)
	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	return bufio.NewScanner(resp.Body)
}

func lines(sc *bufio.Scanner, n int) []string {
	var out []string
	for len(out) < n && sc.Scan() {
		if sc.Text() != "" {
			out = append(out, sc.Text())
		}
	}
	return out
}

func TestStreamFramesAndHeartbeat(t *testing.T) {
	h := NewHub()
	h.Heartbeat = 100 * time.Millisecond
	user := uuid.New()
	sc := serve(t, h, user, time.Now().Add(5*time.Second))
	got := lines(sc, 3)
	want := []string{"retry: 3000", "event: ready", "data: {}"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("opening = %q", got)
	}
	// Past the server's WriteTimeout, the stream still works.
	time.Sleep(500 * time.Millisecond)
	h.Notify(context.Background(), user, Frame{Type: TypeNotification, Data: map[string]string{"id": "n1"}})
	h.Notify(context.Background(), uuid.New(), Frame{Type: TypeNotification, Data: map[string]string{"id": "other"}})
	var events []string
	for _, l := range lines(sc, 12) {
		if l != ": ping" {
			events = append(events, l)
		}
		if len(events) == 2 {
			break
		}
	}
	if strings.Join(events, "|") != `event: notification|data: {"id":"n1"}` {
		t.Fatalf("events = %q", events)
	}
}

func TestStreamEndsAtUntil(t *testing.T) {
	h := NewHub()
	user := uuid.New()
	sc := serve(t, h, user, time.Now().Add(400*time.Millisecond))
	start := time.Now()
	for sc.Scan() {
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("stream lasted %s", d)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.streams) != 0 {
		t.Fatalf("slot not released: %v", h.streams)
	}
}

func TestOpenLimit(t *testing.T) {
	h := NewHub()
	user := uuid.New()
	for i := 0; i < MaxStreamsPerUser; i++ {
		if _, err := h.Open(user); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.Open(user); err != ErrTooMany {
		t.Fatalf("err = %v", err)
	}
	if _, err := h.Open(uuid.New()); err != nil {
		t.Fatal(err)
	}
}

func TestSlowStreamIsDropped(t *testing.T) {
	h := NewHub()
	user := uuid.New()
	c, err := h.Open(user)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= queueSize; i++ {
		h.Notify(context.Background(), user, Frame{Type: TypeMessage})
	}
	select {
	case <-c.s.gone:
	default:
		t.Fatal("a stream that fell behind was kept")
	}
}
