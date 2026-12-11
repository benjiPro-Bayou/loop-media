package integration

import (
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
)

func conversations(t *testing.T, as *user, requests bool) []api.Conversation {
	t.Helper()
	path := "/v1/conversations"
	if requests {
		path += "?requests=true"
	}
	r := do(t, req{method: "GET", path: path, as: as})
	expect(t, r, 200)
	var p api.ConversationPage
	r.json(t, &p)
	return p.Items
}

func listed(cs []api.Conversation, id uuid.UUID) *api.Conversation {
	for i := range cs {
		if cs[i].Id == id {
			return &cs[i]
		}
	}
	return nil
}

// TestMessageRequests covers the OQ-N3 default (ADR 0013): a message from
// someone the recipient does not follow waits in Requests until accepted,
// answered or the recipient follows the sender.
func TestMessageRequests(t *testing.T) {
	alice, bob, carol, eve := signedUp(t), signedUp(t), signedUp(t), signedUp(t)
	send := func(as *user, conv uuid.UUID, body string) {
		t.Helper()
		expect(t, do(t, req{method: "POST", path: "/v1/conversations/" + conv.String() + "/messages", as: as, idem: uuid.NewString(), body: map[string]any{"body": body}}), 201)
	}
	open := func(as *user, with uuid.UUID) uuid.UUID {
		t.Helper()
		r := openConversation(t, as, with)
		expect(t, r, 200)
		var c api.Conversation
		r.json(t, &c)
		if c.Request {
			t.Fatalf("opener sees their own conversation as a request: %+v", c)
		}
		return c.Id
	}

	// Alice writes to Bob, who does not follow her: a request for Bob only.
	ab := open(&alice, bob.ID)
	send(&alice, ab, "hi, loved your video")
	if c := listed(conversations(t, &bob, true), ab); c == nil || !c.Request || !c.Unread {
		t.Fatalf("bob's requests = %+v", conversations(t, &bob, true))
	}
	if listed(conversations(t, &bob, false), ab) != nil {
		t.Fatal("request listed in bob's inbox")
	}
	if c := listed(conversations(t, &alice, false), ab); c == nil || c.Request {
		t.Fatal("alice's own conversation not in her inbox")
	}
	// Bob can read it without accepting.
	expect(t, do(t, req{method: "GET", path: "/v1/conversations/" + ab.String() + "/messages", as: &bob}), 200)
	if listed(conversations(t, &bob, false), ab) != nil {
		t.Fatal("reading accepted the request")
	}

	// Accepting moves it to the inbox; repeating is harmless; outsiders get 404.
	accept := "/v1/conversations/" + ab.String() + "/acceptance"
	expect(t, do(t, req{method: "PUT", path: accept, as: &eve}), 404)
	expect(t, do(t, req{method: "PUT", path: accept, as: &bob}), 204)
	expect(t, do(t, req{method: "PUT", path: accept, as: &bob}), 204)
	if c := listed(conversations(t, &bob, false), ab); c == nil || c.Request {
		t.Fatal("accepted conversation not in bob's inbox")
	}
	if listed(conversations(t, &bob, true), ab) != nil {
		t.Fatal("accepted conversation still in requests")
	}

	// Replying accepts too.
	ca := open(&carol, alice.ID)
	send(&carol, ca, "hello alice")
	if listed(conversations(t, &alice, true), ca) == nil {
		t.Fatal("carol's message not a request for alice")
	}
	send(&alice, ca, "hi carol")
	if listed(conversations(t, &alice, false), ca) == nil || listed(conversations(t, &alice, true), ca) != nil {
		t.Fatal("replying did not accept")
	}

	// A message from someone you follow goes straight to the inbox.
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + eve.ID.String() + "/follow", as: &carol}), 204)
	ec := open(&eve, carol.ID)
	send(&eve, ec, "thanks for the follow")
	if listed(conversations(t, &carol, false), ec) == nil {
		t.Fatal("message from a followed user went to requests")
	}

	// Blocking: a request cannot be accepted.
	be := open(&bob, eve.ID)
	send(&bob, be, "hey eve")
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + bob.ID.String() + "/block", as: &eve}), 204)
	expect(t, do(t, req{method: "PUT", path: "/v1/conversations/" + be.String() + "/acceptance", as: &eve}), 403)
}

// TestSearchHidesBlockedUsers: search leaves out people either side blocked,
// and their videos.
func TestSearchHidesBlockedUsers(t *testing.T) {
	name := "Wombat " + word()
	creator := signedUp(t, withName(name))
	viewer, blocker := signedUp(t), signedUp(t)
	kw := word()
	r := do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: uuid.NewString(),
		body: map[string]any{"content_type": "video/mp4", "size_bytes": 1000, "caption": "Sunset " + kw}})
	expect(t, r, 201)
	var tk api.UploadTicket
	r.json(t, &tk)
	publish(t, tk.VideoId, time.Now())
	hasUser := func(as *user) bool {
		for _, u := range searchUsers(t, as, name).Items {
			if u.Id == creator.ID {
				return true
			}
		}
		return false
	}
	q := "q=" + url.QueryEscape(kw)
	eventually(t, "user and video indexed", func() bool {
		return hasUser(&viewer) && videoIDs(searchVideos(t, &viewer, q))[tk.VideoId]
	})

	// The creator blocks viewer; blocker blocks the creator. Both lose sight of them.
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + viewer.ID.String() + "/block", as: &creator}), 204)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + creator.ID.String() + "/block", as: &blocker}), 204)
	for _, as := range []*user{&viewer, &blocker} {
		if hasUser(as) || videoIDs(searchVideos(t, as, q))[tk.VideoId] {
			t.Fatal("blocked user or their video still in search")
		}
	}
	// Unblocking brings them back.
	expect(t, do(t, req{method: "DELETE", path: "/v1/users/" + viewer.ID.String() + "/block", as: &creator}), 204)
	if !hasUser(&viewer) || !videoIDs(searchVideos(t, &viewer, q))[tk.VideoId] {
		t.Fatal("unblocked user missing from search")
	}
}
