package integration

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
)

// consumed waits until durable has acknowledged every message up to seq.
func consumed(t *testing.T, durable string, seq uint64) {
	t.Helper()
	eventually(t, durable+" to handle stream message", func() bool {
		c, err := jetStream.Consumer(context.Background(), events.Stream, durable)
		if err != nil {
			return false
		}
		info, err := c.Info(context.Background())
		return err == nil && info.AckFloor.Stream >= seq && info.NumAckPending == 0
	})
}

// outboxEvent returns the ID and payload of the newest outbox row with
// subject whose payload field key equals value.
func outboxEvent(t *testing.T, subject, key, value string) (uuid.UUID, []byte) {
	t.Helper()
	var id uuid.UUID
	var payload []byte
	if err := pool.QueryRow(context.Background(), `SELECT id, payload FROM platform.outbox
		WHERE subject = $1 AND payload->>$2 = $3 ORDER BY created_at DESC LIMIT 1`, subject, key, value).Scan(&id, &payload); err != nil {
		t.Fatal(err)
	}
	return id, payload
}

func replay(t *testing.T, consumer, subject string, id uuid.UUID, payload []byte) {
	t.Helper()
	seq, err := events.Replay(context.Background(), jetStream, consumer, subject, id, payload)
	if err != nil {
		t.Fatal(err)
	}
	consumed(t, consumer, seq)
}

// Every core-api consumer must be idempotent: delivery is at least once,
// and administrators replay dead letters (ADR 0013, ADR 0027).
func TestConsumersIgnoreRedeliveredEvents(t *testing.T) {
	alice := signedUp(t)
	bob := signedUp(t, withName("Redelivery "+word()))
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + bob.ID.String() + "/follow", as: &alice}), 204)

	follows := func() int {
		n := 0
		for _, x := range notificationsOf(t, &bob).Items {
			if x.Kind == api.NotificationKindFollow {
				n++
			}
		}
		return n
	}
	engagements := func(id uuid.UUID) int {
		var n int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM analytics.engagements WHERE event_id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	followID, followBody := outboxEvent(t, events.SubjectUserFollowed, "followee_id", bob.ID.String())
	eventually(t, "the follow notification", func() bool { return follows() == 1 })
	eventually(t, "the follow engagement", func() bool { return engagements(followID) == 1 })
	handle := "u" + bob.ID.String()[:8]
	found := func() int {
		n := 0
		for _, u := range searchUsers(t, &alice, "@"+handle).Items {
			if u.Id == bob.ID {
				n++
			}
		}
		return n
	}
	eventually(t, "bob indexed", func() bool { return found() == 1 })

	replay(t, "notifications", events.SubjectUserFollowed, followID, followBody)
	replay(t, "analytics", events.SubjectUserFollowed, followID, followBody)
	createdID, createdBody := outboxEvent(t, events.SubjectUserCreated, "user_id", bob.ID.String())
	replay(t, "search-indexer", events.SubjectUserCreated, createdID, createdBody)

	if n := follows(); n != 1 {
		t.Fatalf("%d follow notifications after a redelivery, want 1", n)
	}
	if n := engagements(followID); n != 1 {
		t.Fatalf("%d engagements after a redelivery, want 1", n)
	}
	if n := found(); n != 1 {
		t.Fatalf("bob found %d times after a redelivery, want 1", n)
	}
}

// flaky is a test consumer that fails until ok is set.
type flaky struct {
	ok   atomic.Bool
	mu   sync.Mutex
	done map[uuid.UUID]int
}

func (f *flaky) handle(_ context.Context, id uuid.UUID, _ string, _ []byte) error {
	if !f.ok.Load() {
		return errors.New("simulated outage")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.done[id]++
	return nil
}

func (f *flaky) handled(id uuid.UUID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.done[id]
}

func publishTest(t *testing.T, subject string, id uuid.UUID) {
	t.Helper()
	msg := &nats.Msg{Subject: events.SubjectPrefix + subject, Data: []byte(`{"n":1}`), Header: nats.Header{}}
	msg.Header.Set(jetstream.MsgIDHeader, id.String())
	if _, err := jetStream.PublishMsg(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
}

func deadLetters(t *testing.T, as *user, query string) []api.DeadLetter {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/admin/dead-letters?limit=100&" + query, as: as})
	expect(t, r, 200)
	var p api.DeadLetterPage
	r.json(t, &p)
	return p.Items
}

func findDeadLetter(items []api.DeadLetter, eventID uuid.UUID) *api.DeadLetter {
	for i := range items {
		if items[i].EventId == eventID {
			return &items[i]
		}
	}
	return nil
}

func TestDeadLettersReplayAndDismiss(t *testing.T) {
	consumer := "test-flaky-" + strings.ToLower(word())
	subject := "test." + strings.ReplaceAll(consumer, "-", "_")
	f := &flaky{done: map[uuid.UUID]int{}}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() {
		_ = events.ConsumeWith(ctx, jetStream, consumer, []string{subject}, f.handle,
			events.Options{MaxDeliver: 2, RetryDelay: 50 * time.Millisecond})
	}()

	adm := newUser(t, withRoles(authz.RoleAdmin), withMFA(time.Minute))
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	for _, id := range ids {
		publishTest(t, subject, id)
	}
	q := "consumer=" + consumer
	eventually(t, "three dead letters", func() bool { return len(deadLetters(t, &adm, q)) == 3 })
	dl := findDeadLetter(deadLetters(t, &adm, q), ids[0])
	if dl == nil || dl.Subject != subject || dl.Deliveries != 2 || dl.Failures != 1 || dl.Status != api.DeadLetterStatusOpen ||
		!strings.Contains(dl.Error, "simulated outage") || dl.Payload != `{"n": 1}` && dl.Payload != `{"n":1}` {
		t.Fatalf("dead letter: %+v", dl)
	}

	// Only administrators with a recent MFA sign-in.
	plain := signedUp(t)
	expect(t, do(t, req{method: "GET", path: "/v1/admin/dead-letters", as: &plain}), 403)
	stale := newUser(t, withRoles(authz.RoleAdmin), withMFA(time.Hour))
	expect(t, do(t, req{method: "POST", path: "/v1/admin/dead-letters/" + dl.Id.String() + "/replay", as: &stale}), 403)

	// The cause is fixed: a replay reaches this consumer with the original
	// event ID, and is audited.
	f.ok.Store(true)
	r := do(t, req{method: "POST", path: "/v1/admin/dead-letters/" + dl.Id.String() + "/replay", as: &adm})
	expect(t, r, 200)
	var got api.DeadLetter
	r.json(t, &got)
	if got.Status != api.DeadLetterStatusReplayed || got.ResolvedBy == nil || *got.ResolvedBy != adm.ID {
		t.Fatalf("replayed: %+v", got)
	}
	eventually(t, "the replayed event handled", func() bool { return f.handled(ids[0]) == 1 })
	var audited int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM audit.events
		WHERE action = 'dead_letter.replayed' AND subject_id = $1 AND actor_id = $2`, dl.Id, adm.ID).Scan(&audited); err != nil || audited != 1 {
		t.Fatalf("audit rows %d, %v", audited, err)
	}
	r = do(t, req{method: "POST", path: "/v1/admin/dead-letters/" + dl.Id.String() + "/replay", as: &adm})
	expect(t, r, 422)
	if p := r.problem(t); !strings.HasSuffix(p.Type, "dead-letter-resolved") {
		t.Fatalf("problem type %q", p.Type)
	}

	// Dismissing closes one without replaying it.
	second := findDeadLetter(deadLetters(t, &adm, q), ids[1])
	expect(t, do(t, req{method: "POST", path: "/v1/admin/dead-letters/" + second.Id.String() + "/dismissal", as: &adm}), 200)
	if f.handled(ids[1]) != 0 {
		t.Fatal("a dismissed event was handled")
	}

	// A replay that fails again reopens the dead letter.
	f.ok.Store(false)
	third := findDeadLetter(deadLetters(t, &adm, q), ids[2])
	expect(t, do(t, req{method: "POST", path: "/v1/admin/dead-letters/" + third.Id.String() + "/replay", as: &adm}), 200)
	eventually(t, "the failed replay to reopen", func() bool {
		x := findDeadLetter(deadLetters(t, &adm, q), ids[2])
		return x != nil && x.Failures == 2 && x.Status == api.DeadLetterStatusOpen
	})
	if open := deadLetters(t, &adm, q); len(open) != 1 {
		t.Fatalf("%d open dead letters, want 1", len(open))
	}
	if done := deadLetters(t, &adm, q+"&status=replayed"); findDeadLetter(done, ids[0]) == nil {
		t.Fatal("replayed dead letter not listed as replayed")
	}
	expect(t, do(t, req{method: "POST", path: "/v1/admin/dead-letters/" + uuid.NewString() + "/dismissal", as: &adm}), 404)
	expect(t, do(t, req{method: "GET", path: "/v1/admin/dead-letters?consumer=Bad%20Name", as: &adm}), 400)
}
