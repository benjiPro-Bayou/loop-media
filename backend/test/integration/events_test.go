package integration

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// sseEvent is one event read from /v1/events.
type sseEvent struct {
	Type string
	Data map[string]string
}

// openEvents starts a stream as u; events arrive on the channel, which is
// closed when the stream ends. The stream is closed at test cleanup.
func openEvents(t *testing.T, token string) (int, <-chan sseEvent) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	r, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/v1/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	out := make(chan sseEvent, 16)
	if resp.StatusCode != 200 {
		resp.Body.Close()
		close(out)
		return resp.StatusCode, out
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	go func() {
		defer close(out)
		defer resp.Body.Close()
		sc := bufio.NewScanner(resp.Body)
		var ev sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "event: "):
				ev.Type = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev.Data)
			case line == "" && ev.Type != "":
				out <- ev
				ev = sseEvent{}
			}
		}
	}()
	return resp.StatusCode, out
}

// nextEvent waits for the next event of the given type, skipping others.
func nextEvent(t *testing.T, ch <-chan sseEvent, typ string) sseEvent {
	t.Helper()
	deadline := time.After(4 * time.Second)
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				t.Fatalf("stream ended while waiting for %q", typ)
			}
			if ev.Type == typ {
				return ev
			}
		case <-deadline:
			t.Fatalf("no %q event", typ)
		}
	}
}

// TestEventStream: the stream opens with ready, then tells each user, on
// every open app, about their own new notifications and messages only
// (ADR 0032).
func TestEventStream(t *testing.T) {
	alice, bob, eve := signedUp(t), signedUp(t), signedUp(t)

	if status, _ := openEvents(t, ""); status != 401 {
		t.Fatalf("anonymous stream: %d", status)
	}
	_, bobs := openEvents(t, bob.token)
	_, bobPhone := openEvents(t, bob.token)
	_, alices := openEvents(t, alice.token)
	_, eves := openEvents(t, eve.token)
	for _, ch := range []<-chan sseEvent{bobs, bobPhone, alices, eves} {
		nextEvent(t, ch, "ready")
	}

	// A follow becomes a notification for bob, through the outbox, the
	// notifications consumer and NATS.
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + bob.ID.String() + "/follow", as: &alice}), 204)
	for _, ch := range []<-chan sseEvent{bobs, bobPhone} {
		ev := nextEvent(t, ch, "notification")
		if ev.Data["kind"] != "follow" || uuid.Validate(ev.Data["id"]) != nil {
			t.Fatalf("notification event = %+v", ev)
		}
	}

	// A message reaches both members, with IDs only.
	r := openConversation(t, &alice, bob.ID)
	expect(t, r, 200)
	var conv struct {
		ID uuid.UUID `json:"id"`
	}
	r.json(t, &conv)
	expect(t, do(t, req{method: "POST", path: "/v1/conversations/" + conv.ID.String() + "/messages", as: &alice, idem: uuid.NewString(), body: map[string]string{"body": "secret words"}}), 201)
	for _, ch := range []<-chan sseEvent{bobs, alices} {
		ev := nextEvent(t, ch, "message")
		if ev.Data["conversation_id"] != conv.ID.String() || ev.Data["message_id"] == "" || len(ev.Data) != 2 {
			t.Fatalf("message event = %+v", ev)
		}
	}

	// Eve hears about none of it.
	select {
	case ev := <-eves:
		t.Fatalf("eve got %+v", ev)
	case <-time.After(300 * time.Millisecond):
	}
}

// TestEventStreamLimits: 5 streams per user, and a stream ends when its
// token expires.
func TestEventStreamLimits(t *testing.T) {
	u := signedUp(t)
	for i := 0; i < 5; i++ {
		status, ch := openEvents(t, u.token)
		if status != 200 {
			t.Fatalf("stream %d: %d", i+1, status)
		}
		nextEvent(t, ch, "ready")
	}
	r := do(t, req{method: "GET", path: "/v1/events", as: &u})
	expect(t, r, 429)

	// A token that expires in 2 s ends its stream then.
	id := uuid.New()
	tok, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": issuer, "aud": "core-api", "sub": id.String(), "exp": time.Now().Add(2 * time.Second).Unix(),
		"preferred_username": "u" + id.String()[:8], "acr": "password",
	}).SignedString(signKey)
	if err != nil {
		t.Fatal(err)
	}
	status, ch := openEvents(t, tok)
	if status != 200 {
		t.Fatalf("short token: %d", status)
	}
	nextEvent(t, ch, "ready")
	start := time.Now()
	for range ch {
	}
	if d := time.Since(start); d > 3500*time.Millisecond {
		t.Fatalf("stream outlived its token by %s", d)
	}
}
