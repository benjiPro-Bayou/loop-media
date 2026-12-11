package integration

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/live"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

func withBirthdate(d string) userOpt {
	return func(c jwt.MapClaims) {
		if d == "" {
			delete(c, "birthdate")
		} else {
			c["birthdate"] = d
		}
	}
}

// TestLiveEligibility covers the OQ-L4 default: 18 or older (from the
// birth date claim), an account at least 30 days old, no active strike.
func TestLiveEligibility(t *testing.T) {
	mod := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	adult := signedUp(t)
	minor := signedUp(t, withBirthdate(time.Now().AddDate(-17, 0, 0).Format(time.DateOnly)))
	unknown := signedUp(t, withBirthdate(""))
	struck := signedUp(t)

	el := func(u *user) api.LiveEligibility {
		return liveCall[api.LiveEligibility](t, req{method: "GET", path: "/v1/live/eligibility", as: u}, 200)
	}
	create := func(u *user) response {
		return do(t, req{method: "POST", path: "/v1/live/streams", as: u, idem: uuid.NewString(), body: map[string]any{"title": "Hello"}})
	}
	if e := el(&adult); !e.Eligible || len(e.Reasons) != 0 {
		t.Fatalf("adult = %+v", e)
	}
	for _, c := range []struct {
		u    *user
		want string
	}{{&minor, "under_age"}, {&unknown, "age_unknown"}} {
		if e := el(c.u); e.Eligible || len(e.Reasons) != 1 || string(e.Reasons[0]) != c.want {
			t.Fatalf("eligibility = %+v, want %s", e, c.want)
		}
		r := create(c.u)
		expect(t, r, 422)
		if p := r.problem(t); !strings.HasSuffix(p.Type, "/live-not-eligible") {
			t.Fatalf("problem = %+v", p)
		}
	}

	// A strike blocks going LIVE until it no longer counts.
	expect(t, act(t, &mod, struck.ID, map[string]any{"action": "strike", "reason": "Spam or scams"}), 200)
	if e := el(&struck); e.Eligible || string(e.Reasons[0]) != "active_strike" {
		t.Fatalf("struck = %+v", e)
	}
	expect(t, create(&struck), 422)

	// Account age, with the production 30 days (the shared harness uses 0).
	svc := live.New(pool, live.Config{IngestURL: "rtmp://ingest.test:1935/app", MinAge: live.DefaultMinAge, MinAccountAge: live.DefaultMinAccountAge},
		nil, authz.StepUpPolicy{}, live.Deps{People: users.New(pool), Strikes: moderation.NewStandingCache(pool, 0)})
	born := time.Date(1990, 5, 17, 0, 0, 0, 0, time.UTC)
	ctx := authz.WithPrincipal(context.Background(), authz.Principal{UserID: adult.ID, BirthDate: &born})
	e, err := svc.Eligibility(ctx)
	if err != nil || e.Eligible || len(e.Reasons) != 1 || e.Reasons[0] != live.ReasonAccountTooNew {
		t.Fatalf("new account = %+v %v", e, err)
	}
	if _, err := pool.Exec(context.Background(), `UPDATE users.users SET created_at = now() - interval '31 days' WHERE id = $1`, adult.ID); err != nil {
		t.Fatal(err)
	}
	if e, err := svc.Eligibility(ctx); err != nil || !e.Eligible {
		t.Fatalf("31-day account = %+v %v", e, err)
	}
}

// TestLiveFollowersOnly: only followers, the creator and moderators can
// watch; the playlist carries a ticket the media server's playback
// admission checks.
func TestLiveFollowersOnly(t *testing.T) {
	creator, fan, stranger := signedUp(t), signedUp(t), signedUp(t)
	mod := signedUp(t, withRoles(authz.RoleModerator))
	admit := liveSvc(authz.StepUpPolicy{}, live.Deps{})
	ctx := context.Background()
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + creator.ID.String() + "/follow", as: &fan}), 204)

	setup := liveCall[api.LiveStreamSetup](t, req{method: "POST", path: "/v1/live/streams", as: &creator, idem: uuid.NewString(),
		body: map[string]any{"title": "Fans only", "followers_only": true}}, 201)
	if !setup.Stream.FollowersOnly {
		t.Fatalf("setup = %+v", setup.Stream)
	}
	id := setup.Stream.Id
	if v, err := admit.Admit(ctx, live.Admission{Direction: "incoming", Status: "opening", URL: "rtmp://ome:1935/app/" + setup.StreamKey}); err != nil || !v.Allowed {
		t.Fatalf("publish = %+v %v", v, err)
	}
	path := "/v1/live/streams/" + id.String()

	// The list shows it, without a playlist.
	page := liveCall[api.LiveStreamPage](t, req{method: "GET", path: "/v1/live/streams?limit=100", as: &stranger}, 200)
	found := false
	for _, s := range page.Items {
		if s.Id == id {
			found = true
			if s.Playback != nil || !s.FollowersOnly {
				t.Fatalf("listed = %+v", s)
			}
		}
	}
	if !found {
		t.Fatal("followers-only stream not listed")
	}
	// Strangers cannot watch or chat; followers and moderators can.
	expect(t, do(t, req{method: "GET", path: path, as: &stranger}), 403)
	expect(t, do(t, req{method: "POST", path: path + "/watch", as: &stranger}), 403)
	expect(t, do(t, req{method: "GET", path: path + "/chat", as: &stranger}), 403)
	expect(t, do(t, req{method: "GET", path: path, as: &mod}), 200)
	st := liveCall[api.LiveStream](t, req{method: "POST", path: path + "/watch", as: &fan}, 200)
	if st.Playback == nil || !strings.Contains(st.Playback.HlsUrl, "t=") {
		t.Fatalf("fan playback = %+v", st.Playback)
	}

	// Playback admission: the fan's ticket opens it; no ticket, a forged one
	// or a ticket for another stream does not.
	play := func(raw string) bool {
		v, err := admit.Admit(ctx, live.Admission{Direction: "outgoing", Status: "opening", URL: raw})
		if err != nil {
			t.Fatal(err)
		}
		return v.Allowed
	}
	good := strings.Replace(st.Playback.HlsUrl, "http://live.test", "http://ome:3333", 1)
	if !play(good) {
		t.Fatal("valid ticket refused")
	}
	u, _ := url.Parse(good)
	q := u.Query()
	bare := *u
	bare.RawQuery = ""
	if play(bare.String()) {
		t.Fatal("no ticket admitted")
	}
	q.Set("u", stranger.ID.String())
	forged := *u
	forged.RawQuery = q.Encode()
	if play(forged.String()) {
		t.Fatal("ticket for another viewer admitted")
	}
	other := strings.Replace(good, id.String(), uuid.NewString(), 1)
	if play(other) {
		t.Fatal("ticket for an unknown stream admitted")
	}
	// Public streams need no ticket.
	pub := liveCall[api.LiveStreamSetup](t, req{method: "POST", path: "/v1/live/streams", as: &fan, idem: uuid.NewString(), body: map[string]any{"title": "Open"}}, 201)
	if !play("http://ome:3333/app/" + pub.Stream.Id.String() + "/llhls.m3u8") {
		t.Fatal("public stream refused")
	}
	expect(t, do(t, req{method: "POST", path: path + "/end", as: &creator}), 200)
}
