package integration

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/notifications"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/mail"
)

type fakeAddresses map[uuid.UUID]string

func (f fakeAddresses) Email(_ context.Context, id uuid.UUID) (string, error) {
	if a, ok := f[id]; ok {
		return a, nil
	}
	return "", notifications.ErrNoAddress
}

type fakeMail struct {
	mu   sync.Mutex
	sent []mail.Message
	fail error
}

func (f *fakeMail) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.sent = append(f.sent, m)
	return nil
}

// TestEmailNotices: enforcement and appeal events become one email each,
// a redelivered event is not sent twice, a failed send is retried, and
// users without an address or other events get nothing (ADR 0030).
func TestEmailNotices(t *testing.T) {
	ctx := context.Background()
	user, other := uuid.New(), uuid.New()
	box := &fakeMail{}
	e := notifications.NewEmailer(pool, fakeAddresses{user: "creator@loop.test"}, box)
	handle := func(id uuid.UUID, subject string, p map[string]any) error {
		b, _ := json.Marshal(p)
		return e.Handle(ctx, id, subject, b)
	}

	removed := uuid.New()
	for range 2 { // second call = JetStream redelivery
		if err := handle(removed, events.SubjectContentRemoved, map[string]any{"video_id": uuid.New(), "creator_id": user, "reason": "Violence or dangerous acts"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(box.sent) != 1 || box.sent[0].To != "creator@loop.test" || box.sent[0].Subject != "Your video was removed from Loop" ||
		!strings.Contains(box.sent[0].Body, "Reason: Violence or dangerous acts") {
		t.Fatalf("after removal: %+v", box.sent)
	}

	box.fail = errors.New("relay down")
	suspended := uuid.New()
	if err := handle(suspended, events.SubjectAccountActioned, map[string]any{"user_id": user, "action": "suspend", "reason": "Spam"}); err == nil {
		t.Fatal("a failed send was acknowledged")
	}
	box.fail = nil
	if err := handle(suspended, events.SubjectAccountActioned, map[string]any{"user_id": user, "action": "suspend", "reason": "Spam"}); err != nil {
		t.Fatal(err)
	}
	if len(box.sent) != 2 || box.sent[1].Subject != "Your Loop account is suspended" {
		t.Fatalf("after retry: %+v", box.sent)
	}

	if err := handle(uuid.New(), events.SubjectAppealDecided, map[string]any{"user_id": user, "appeal_id": uuid.New(), "status": "overturned"}); err != nil {
		t.Fatal(err)
	}
	// No address, an unknown action, and an event that stays in-app.
	for _, c := range []struct {
		subject string
		p       map[string]any
	}{
		{events.SubjectAccountActioned, map[string]any{"user_id": other, "action": "ban"}},
		{events.SubjectAccountActioned, map[string]any{"user_id": user, "action": "unknown"}},
		{events.SubjectUserFollowed, map[string]any{"follower_id": other, "followee_id": user}},
	} {
		if err := handle(uuid.New(), c.subject, c.p); err != nil {
			t.Fatal(err)
		}
	}
	if len(box.sent) != 3 || box.sent[2].Subject != "Your Loop appeal was accepted" {
		t.Fatalf("final: %+v", box.sent)
	}
}
