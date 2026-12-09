package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
)

// eventually retries f until it returns true or 10 seconds pass.
func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if f() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func notificationsOf(t *testing.T, u *user) api.NotificationPage {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/notifications?limit=100", as: u})
	expect(t, r, 200)
	var p api.NotificationPage
	r.json(t, &p)
	return p
}

func unread(t *testing.T, u *user) int64 {
	t.Helper()
	r := do(t, req{method: "GET", path: "/v1/notifications/unread", as: u})
	expect(t, r, 200)
	var c api.UnreadCount
	r.json(t, &c)
	return c.Count
}

func TestRelayPublishesEachOutboxRowOnce(t *testing.T) {
	alice, bob := signedUp(t), signedUp(t)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + bob.ID.String() + "/follow", as: &alice}), 204)
	var id uuid.UUID
	if err := pool.QueryRow(context.Background(),
		`SELECT id FROM platform.outbox WHERE subject = 'user.followed' AND payload->>'followee_id' = $1`, bob.ID.String()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the relay to mark the row sent", func() bool {
		var sent bool
		_ = pool.QueryRow(context.Background(), `SELECT sent_at IS NOT NULL FROM platform.outbox WHERE id = $1`, id).Scan(&sent)
		return sent
	})
	stream, err := jetStream.Stream(context.Background(), events.Stream)
	if err != nil {
		t.Fatal(err)
	}
	before, _ := stream.Info(context.Background())

	// A crash between publish and commit sends the row again; JetStream
	// de-duplicates it by its ID.
	if _, err := pool.Exec(context.Background(), `UPDATE platform.outbox SET sent_at = NULL WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the relay to resend the row", func() bool {
		var sent bool
		_ = pool.QueryRow(context.Background(), `SELECT sent_at IS NOT NULL FROM platform.outbox WHERE id = $1`, id).Scan(&sent)
		return sent
	})
	after, _ := stream.Info(context.Background())
	if after.State.Msgs < before.State.Msgs {
		t.Fatalf("stream lost messages: %d -> %d", before.State.Msgs, after.State.Msgs)
	}
	msg, err := stream.GetLastMsgForSubject(context.Background(), events.SubjectPrefix+events.SubjectUserFollowed)
	if err != nil {
		t.Fatal(err)
	}
	if msg.Header.Get("Nats-Msg-Id") == "" {
		t.Fatal("published without a Nats-Msg-Id")
	}
	// Only one notification despite the resend.
	eventually(t, "the follow notification", func() bool { return len(notificationsOf(t, &bob).Items) == 1 })
	time.Sleep(300 * time.Millisecond)
	if n := len(notificationsOf(t, &bob).Items); n != 1 {
		t.Fatalf("notifications after resend = %d, want 1", n)
	}
}

func TestActivityNotifications(t *testing.T) {
	creator, fan := signedUp(t), signedUp(t)
	vid := publishedVideo(t, &creator)
	base := "/v1/videos/" + vid.String()
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + creator.ID.String() + "/follow", as: &fan}), 204)
	expect(t, do(t, req{method: "PUT", path: base + "/like", as: &fan}), 204)
	expect(t, do(t, req{method: "POST", path: base + "/comments", as: &fan, idem: uuid.NewString(), body: map[string]any{"body": "love it"}}), 201)
	// The creator's own like and comment notify nobody.
	expect(t, do(t, req{method: "PUT", path: base + "/like", as: &creator}), 204)
	expect(t, do(t, req{method: "POST", path: base + "/comments", as: &creator, idem: uuid.NewString(), body: map[string]any{"body": "thanks"}}), 201)

	eventually(t, "three notifications", func() bool { return len(notificationsOf(t, &creator).Items) >= 3 })
	time.Sleep(300 * time.Millisecond)
	page := notificationsOf(t, &creator)
	kinds := map[api.NotificationKind]int{}
	for _, n := range page.Items {
		kinds[n.Kind]++
		if n.ActorId == nil || *n.ActorId != fan.ID {
			t.Errorf("%s notification actor = %v, want the fan", n.Kind, n.ActorId)
		}
		if n.Read {
			t.Errorf("%s notification already read", n.Kind)
		}
	}
	if len(page.Items) != 3 || kinds["follow"] != 1 || kinds["like"] != 1 || kinds["comment"] != 1 {
		t.Fatalf("notifications = %+v", kinds)
	}
	if got := unread(t, &creator); got != 3 {
		t.Fatalf("unread = %d, want 3", got)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/notifications/read", as: &creator}), 204)
	if got := unread(t, &creator); got != 0 {
		t.Fatalf("unread after marking read = %d", got)
	}
	if len(notificationsOf(t, &fan).Items) != 0 {
		t.Fatal("the fan was notified of their own actions")
	}
}

func TestReporterIsToldTheOutcome(t *testing.T) {
	creator, reporter := signedUp(t), signedUp(t)
	mod := signedUp(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	vid := publishedVideo(t, &creator)
	_, rep := report(t, &reporter, map[string]any{"target_type": "video", "target_id": vid, "reason": "Spam or scams"})
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/reports/" + rep.Id.String() + "/decision", as: &mod,
		idem: uuid.NewString(), body: map[string]any{"status": "no_violation"}}), 200)
	eventually(t, "the outcome notification", func() bool {
		for _, n := range notificationsOf(t, &reporter).Items {
			if n.Kind == "report_decided" && n.ReportId != nil && *n.ReportId == rep.Id && n.Status == "no_violation" && n.ActorId == nil {
				return true
			}
		}
		return false
	})
}

func openConversation(t *testing.T, as *user, with uuid.UUID) response {
	t.Helper()
	return do(t, req{method: "POST", path: "/v1/conversations", as: as, body: map[string]any{"user_id": with}})
}

func TestDirectMessages(t *testing.T) {
	alice, bob, eve := signedUp(t), signedUp(t), signedUp(t)

	r := openConversation(t, &alice, bob.ID)
	expect(t, r, 200)
	var conv api.Conversation
	r.json(t, &conv)
	if conv.OtherUserId != bob.ID || conv.LastMessage != nil {
		t.Fatalf("conversation = %+v", conv)
	}
	// Either side opening it again gets the same conversation.
	var again api.Conversation
	r = openConversation(t, &bob, alice.ID)
	expect(t, r, 200)
	r.json(t, &again)
	if again.Id != conv.Id || again.OtherUserId != alice.ID {
		t.Fatalf("reopened = %+v, want %s", again, conv.Id)
	}
	// Empty conversations are not listed.
	var list api.ConversationPage
	do(t, req{method: "GET", path: "/v1/conversations", as: &bob}).json(t, &list)
	if len(list.Items) != 0 {
		t.Fatalf("empty conversation listed: %+v", list.Items)
	}

	msgs := "/v1/conversations/" + conv.Id.String() + "/messages"
	for _, body := range []string{"hi bob", "see you at 7?"} {
		expect(t, do(t, req{method: "POST", path: msgs, as: &alice, idem: uuid.NewString(), body: map[string]any{"body": body}}), 201)
	}
	r = do(t, req{method: "GET", path: "/v1/conversations", as: &bob})
	expect(t, r, 200)
	r.json(t, &list)
	if len(list.Items) != 1 || !list.Items[0].Unread || list.Items[0].LastMessage == nil || list.Items[0].LastMessage.Body != "see you at 7?" {
		t.Fatalf("bob's conversations = %+v", list.Items)
	}
	do(t, req{method: "GET", path: "/v1/conversations", as: &alice}).json(t, &list)
	if len(list.Items) != 1 || list.Items[0].Unread {
		t.Fatal("the sender sees their own message as unread")
	}

	var page api.MessagePage
	r = do(t, req{method: "GET", path: msgs + "?limit=1", as: &bob})
	expect(t, r, 200)
	r.json(t, &page)
	if len(page.Items) != 1 || page.Items[0].Body != "see you at 7?" || page.NextCursor == nil {
		t.Fatalf("first page = %+v", page)
	}
	r = do(t, req{method: "GET", path: msgs + "?limit=1&cursor=" + *page.NextCursor, as: &bob})
	r.json(t, &page)
	if len(page.Items) != 1 || page.Items[0].Body != "hi bob" {
		t.Fatalf("second page = %+v", page)
	}

	expect(t, do(t, req{method: "POST", path: "/v1/conversations/" + conv.Id.String() + "/read", as: &bob}), 204)
	do(t, req{method: "GET", path: "/v1/conversations", as: &bob}).json(t, &list)
	if list.Items[0].Unread {
		t.Fatal("still unread after marking read")
	}

	// Outsiders cannot see or post; the conversation does not exist for them.
	expect(t, do(t, req{method: "GET", path: msgs, as: &eve}), 404)
	expect(t, do(t, req{method: "POST", path: msgs, as: &eve, idem: uuid.NewString(), body: map[string]any{"body": "hey"}}), 404)
	expect(t, do(t, req{method: "POST", path: "/v1/conversations/" + conv.Id.String() + "/read", as: &eve}), 404)

	// Blocking stops messages both ways and new conversations.
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + alice.ID.String() + "/block", as: &bob}), 204)
	expect(t, do(t, req{method: "POST", path: msgs, as: &alice, idem: uuid.NewString(), body: map[string]any{"body": "?"}}), 403)
	expect(t, openConversation(t, &alice, bob.ID), 403)

	expect(t, openConversation(t, &alice, alice.ID), 422)
	expect(t, openConversation(t, &alice, uuid.New()), 404)
	expect(t, do(t, req{method: "POST", path: msgs, as: &alice, idem: uuid.NewString(), body: map[string]any{"body": "   "}}), 400)

	// The event carries IDs, never the text.
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM platform.outbox WHERE subject = 'message.sent' AND payload->>'conversation_id' = $1 AND NOT payload ? 'body'`,
		conv.Id.String()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("message.sent events = %d, want 2", n)
	}
}
