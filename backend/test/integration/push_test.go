package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/notifications"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/push"
)

type fakePush struct {
	mu   sync.Mutex
	sent []push.Message
}

func (f *fakePush) Send(_ context.Context, m push.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(m.Token) > 4 && m.Token[:4] == "gone" {
		return push.ErrUnregistered
	}
	f.sent = append(f.sent, m)
	return nil
}

func pushTokens(t *testing.T, id uuid.UUID) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT token FROM notifications.push_devices WHERE user_id = $1`, id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// TestPushDevices: register, replace, move a token, the 10-device cap and
// sign-out; only the owner removes a device (ADR 0031).
func TestPushDevices(t *testing.T) {
	a, b := signedUp(t), signedUp(t)
	dev := uuid.New()
	tok := "tok-" + uuid.NewString()
	path := "/v1/push/devices/" + dev.String()
	expect(t, do(t, req{method: "PUT", path: path, as: &a, body: map[string]string{"token": tok, "platform": "android"}}), 204)
	expect(t, do(t, req{method: "PUT", path: path, as: &a, body: map[string]string{"token": tok, "platform": "android"}}), 204)
	expect(t, do(t, req{method: "PUT", path: path, as: &a, body: map[string]string{"token": "bad token", "platform": "android"}}), 400)
	expect(t, do(t, req{method: "PUT", path: path, as: &a, body: map[string]string{"token": tok, "platform": "web"}}), 400)
	if got := pushTokens(t, a.ID); len(got) != 1 || got[0] != tok {
		t.Fatalf("a: %v", got)
	}
	// b cannot remove a's device; b signing in on it takes it over.
	expect(t, do(t, req{method: "DELETE", path: path, as: &b}), 204)
	if len(pushTokens(t, a.ID)) != 1 {
		t.Fatal("another user removed the device")
	}
	expect(t, do(t, req{method: "PUT", path: path, as: &b, body: map[string]string{"token": tok, "platform": "android"}}), 204)
	if len(pushTokens(t, a.ID)) != 0 || len(pushTokens(t, b.ID)) != 1 {
		t.Fatal("the device did not move to the user signed in on it")
	}
	// The same token registered from a new install leaves the old one.
	dev2 := uuid.New()
	expect(t, do(t, req{method: "PUT", path: "/v1/push/devices/" + dev2.String(), as: &b, body: map[string]string{"token": tok, "platform": "android"}}), 204)
	var n int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications.push_devices WHERE token = $1`, tok).Scan(&n)
	if n != 1 {
		t.Fatalf("token on %d devices", n)
	}
	expect(t, do(t, req{method: "DELETE", path: "/v1/push/devices/" + dev2.String(), as: &b}), 204)
	if len(pushTokens(t, b.ID)) != 0 {
		t.Fatal("sign-out left the device")
	}
	// At most MaxDevices per user.
	for i := range notifications.MaxDevices + 2 {
		expect(t, do(t, req{method: "PUT", path: "/v1/push/devices/" + uuid.NewString(), as: &a,
			body: map[string]string{"token": fmt.Sprintf("cap-%s-%d", a.ID, i), "platform": "ios"}}), 204)
	}
	if got := pushTokens(t, a.ID); len(got) != notifications.MaxDevices {
		t.Fatalf("a has %d devices", len(got))
	}
}

// TestPushNotices: activity reaches every device once, unregistered tokens
// are forgotten, and nothing is pushed to users without devices.
func TestPushNotices(t *testing.T) {
	ctx := context.Background()
	a, other := signedUp(t), signedUp(t)
	good := "good-" + uuid.NewString()
	for _, tok := range []string{good, "gone-" + uuid.NewString()} {
		expect(t, do(t, req{method: "PUT", path: "/v1/push/devices/" + uuid.NewString(), as: &a, body: map[string]string{"token": tok, "platform": "android"}}), 204)
	}
	box := &fakePush{}
	p := notifications.NewPusher(pool, box)
	ev := uuid.New()
	body, _ := json.Marshal(map[string]any{"follower_id": other.ID, "followee_id": a.ID})
	for range 2 {
		if err := p.Handle(ctx, ev, events.SubjectUserFollowed, body); err != nil {
			t.Fatal(err)
		}
	}
	if len(box.sent) != 1 || box.sent[0].Token != good || box.sent[0].Title != "New follower" || box.sent[0].Data["kind"] != "follow" {
		t.Fatalf("sent %+v", box.sent)
	}
	if got := pushTokens(t, a.ID); len(got) != 1 || got[0] != good {
		t.Fatalf("tokens after send: %v", got)
	}
	// Someone without devices.
	body, _ = json.Marshal(map[string]any{"follower_id": a.ID, "followee_id": other.ID})
	if err := p.Handle(ctx, uuid.New(), events.SubjectUserFollowed, body); err != nil || len(box.sent) != 1 {
		t.Fatalf("pushed to a user without devices: %v %d", err, len(box.sent))
	}
}
