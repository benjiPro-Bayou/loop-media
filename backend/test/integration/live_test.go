package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/live"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

func liveCall[T any](t *testing.T, r req, status int) T {
	t.Helper()
	res := do(t, r)
	expect(t, res, status)
	var out T
	if status < 300 {
		res.json(t, &out)
	}
	return out
}

func TestLiveStreamLifecycle(t *testing.T) {
	creator, viewer := signedUp(t), signedUp(t)
	mod := signedUp(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	admit := liveSvc(authz.StepUpPolicy{ACR: "mfa", MaxAge: 5 * time.Minute}, live.Deps{})
	ctx := context.Background()

	// Set up; a second setup retires the unused first key.
	first := liveCall[api.LiveStreamSetup](t, req{method: "POST", path: "/v1/live/streams", as: &creator, idem: uuid.NewString(),
		body: map[string]any{"title": " Walnut table ", "topic": "DIY"}}, 201)
	setup := liveCall[api.LiveStreamSetup](t, req{method: "POST", path: "/v1/live/streams", as: &creator, idem: uuid.NewString(),
		body: map[string]any{"title": "Walnut table"}}, 201)
	if setup.IngestUrl != "rtmp://ingest.test:1935/app" || !strings.HasPrefix(setup.StreamKey, "lk_") || setup.Stream.Status != "created" ||
		setup.Stream.Playback != nil || first.Stream.Title != "Walnut table" {
		t.Fatalf("setup = %+v", setup)
	}
	id := setup.Stream.Id
	path := "/v1/live/streams/" + id.String()
	// Not visible to others before it starts; no chat yet.
	expect(t, do(t, req{method: "GET", path: path, as: &viewer}), 404)

	// The retired key is refused; a made-up key too; the real key goes live
	// under the stream's ID.
	for _, key := range []string{first.StreamKey, "lk_nope", "not-a-key"} {
		v, err := admit.Admit(ctx, live.Admission{Direction: "incoming", Status: "opening", URL: "rtmp://ome:1935/app/" + key})
		if err != nil || v.Allowed {
			t.Fatalf("key %q admitted: %+v %v", key, v, err)
		}
	}
	v, err := admit.Admit(ctx, live.Admission{Direction: "incoming", Status: "opening", URL: "rtmp://ome:1935/app/" + setup.StreamKey})
	if err != nil || !v.Allowed || v.NewURL != "rtmp://ome:1935/app/"+id.String() {
		t.Fatalf("admission = %+v %v", v, err)
	}

	// Viewers find it, watch and chat.
	page := liveCall[api.LiveStreamPage](t, req{method: "GET", path: "/v1/live/streams?limit=100", as: &viewer}, 200)
	found := false
	for _, s := range page.Items {
		found = found || s.Id == id
	}
	if !found {
		t.Fatal("LIVE stream missing from the list")
	}
	w := liveCall[api.LiveStream](t, req{method: "POST", path: path + "/watch", as: &viewer}, 200)
	if w.Status != "live" || w.Viewers != 1 || w.PeakViewers != 1 || w.Playback == nil ||
		w.Playback.HlsUrl != "http://live.test/app/"+id.String()+"/llhls.m3u8" {
		t.Fatalf("watch = %+v", w)
	}
	for i := range live.ChatBurst {
		liveCall[api.LiveChatMessage](t, req{method: "POST", path: path + "/chat", as: &viewer, idem: uuid.NewString(),
			body: map[string]any{"body": " hi " + string(rune('a'+i))}}, 201)
	}
	expect(t, do(t, req{method: "POST", path: path + "/chat", as: &viewer, idem: uuid.NewString(), body: map[string]any{"body": "too fast"}}), 422)
	chat := liveCall[api.LiveChatPage](t, req{method: "GET", path: path + "/chat?limit=3", as: &creator}, 200)
	if len(chat.Items) != 3 || chat.Items[2].Body != "hi e" || chat.NextCursor == nil {
		t.Fatalf("chat = %+v", chat)
	}
	more := liveCall[api.LiveChatPage](t, req{method: "GET", path: path + "/chat?cursor=" + *chat.NextCursor, as: &creator}, 200)
	if len(more.Items) != 0 || more.NextCursor == nil || *more.NextCursor != *chat.NextCursor {
		t.Fatalf("poll = %+v", more)
	}

	// A second setup while LIVE is refused; only the creator can end it.
	expect(t, do(t, req{method: "POST", path: "/v1/live/streams", as: &creator, idem: uuid.NewString(), body: map[string]any{"title": "again"}}), 409)
	expect(t, do(t, req{method: "POST", path: path + "/end", as: &viewer}), 404)

	// A moderator stops it: audited, and the key can't reconnect.
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/live/" + id.String() + "/stop", as: &viewer, idem: uuid.NewString(),
		body: map[string]any{"reason": "x"}}), 403)
	s := liveCall[api.LiveStream](t, req{method: "POST", path: "/v1/moderation/live/" + id.String() + "/stop", as: &mod, idem: uuid.NewString(),
		body: map[string]any{"reason": "Dangerous activity"}}, 200)
	if s.Status != "stopped" || s.StopReason != "Dangerous activity" || s.Playback != nil || s.EndedAt == nil {
		t.Fatalf("stopped = %+v", s)
	}
	if v, _ := admit.Admit(ctx, live.Admission{Direction: "incoming", Status: "opening", URL: "rtmp://ome:1935/app/" + setup.StreamKey}); v.Allowed {
		t.Fatal("stopped stream's key reconnected")
	}
	expect(t, do(t, req{method: "POST", path: path + "/chat", as: &viewer, idem: uuid.NewString(), body: map[string]any{"body": "hello?"}}), 422)
	expect(t, do(t, req{method: "GET", path: "/v1/moderation/live", as: &viewer}), 403)
	mon := liveCall[api.LiveMonitor](t, req{method: "GET", path: "/v1/moderation/live", as: &mod}, 200)
	if mon.StoppedLastHour < 1 || len(mon.RecentStops) == 0 || mon.RecentStops[0].Id != id {
		t.Fatalf("monitor = %+v", mon)
	}
	admin := signedUp(t, withRoles(authz.RoleAdmin), withMFA(time.Minute))
	log := liveCall[api.AuditEventPage](t, req{method: "GET", path: "/v1/admin/audit?subject_id=" + id.String(), as: &admin}, 200)
	if len(log.Items) != 1 || log.Items[0].Action != "live.stopped" {
		t.Fatalf("audit = %+v", log.Items)
	}
	mine := liveCall[api.LiveStreamPage](t, req{method: "GET", path: "/v1/live/streams/mine", as: &creator}, 200)
	if len(mine.Items) != 2 || mine.Items[0].Id != id || mine.Items[1].Status != "ended" {
		t.Fatalf("mine = %+v", mine.Items)
	}
}

// A dropped encoder gets ReconnectGrace to come back with the same key
// (ADR 0048); after that the stream ends.
func TestLiveEncoderDisconnectEndsTheStream(t *testing.T) {
	creator := signedUp(t)
	admit := liveSvc(authz.StepUpPolicy{}, live.Deps{})
	ctx := context.Background()
	setup := liveCall[api.LiveStreamSetup](t, req{method: "POST", path: "/v1/live/streams", as: &creator, idem: uuid.NewString(),
		body: map[string]any{"title": "Quick one"}}, 201)
	url := "rtmp://ome:1935/app/" + setup.StreamKey
	if v, _ := admit.Admit(ctx, live.Admission{Direction: "incoming", Status: "opening", URL: url}); !v.Allowed {
		t.Fatal("not admitted")
	}
	// Closing arrives with the renamed URL (stream ID).
	if _, err := admit.Admit(ctx, live.Admission{Direction: "incoming", Status: "closing", URL: "rtmp://ome:1935/app/" + setup.Stream.Id.String()}); err != nil {
		t.Fatal(err)
	}
	get := func() api.LiveStream {
		return liveCall[api.LiveStream](t, req{method: "GET", path: "/v1/live/streams/" + setup.Stream.Id.String(), as: &creator}, 200)
	}
	if s := get(); s.Status != "live" || s.Reconnecting == nil || !*s.Reconnecting {
		t.Fatalf("after disconnect = %+v", s)
	}
	// The phone comes back within the grace with the same key.
	if v, _ := admit.Admit(ctx, live.Admission{Direction: "incoming", Status: "opening", URL: url}); !v.Allowed {
		t.Fatal("reconnect not admitted")
	}
	if s := get(); s.Status != "live" || s.Reconnecting != nil {
		t.Fatalf("after reconnect = %+v", s)
	}
	// A sweep inside the grace changes nothing.
	if _, err := admit.Admit(ctx, live.Admission{Direction: "incoming", Status: "closing", URL: "rtmp://ome:1935/app/" + setup.Stream.Id.String()}); err != nil {
		t.Fatal(err)
	}
	if n, err := live.EndDropped(ctx, pool, time.Now(), live.ReconnectGrace); err != nil || get().Status != "live" {
		t.Fatalf("early sweep ended %d streams, %v", n, err)
	}
	// Past the grace, it ends.
	if _, err := live.EndDropped(ctx, pool, time.Now().Add(live.ReconnectGrace+time.Second), live.ReconnectGrace); err != nil {
		t.Fatal(err)
	}
	if s := get(); s.Status != "ended" || s.EndedAt == nil {
		t.Fatalf("after grace = %+v", s)
	}
	var ends int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform.outbox WHERE subject = 'live.ended' AND payload->>'stream_id' = $1`, setup.Stream.Id.String()).Scan(&ends); err != nil || ends != 1 {
		t.Fatalf("live.ended events = %d, %v", ends, err)
	}
	// Ending again is harmless; a new stream can be set up.
	liveCall[api.LiveStream](t, req{method: "POST", path: "/v1/live/streams/" + setup.Stream.Id.String() + "/end", as: &creator}, 200)
	liveCall[api.LiveStreamSetup](t, req{method: "POST", path: "/v1/live/streams", as: &creator, idem: uuid.NewString(), body: map[string]any{"title": "Again"}}, 201)
}
