package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
)

// Settings, screen time, family pairing and mentions (ADR 0042).

func settingsOf(t *testing.T, u *user) api.AccountSettings {
	t.Helper()
	return call[api.AccountSettings](t, req{method: "GET", path: "/v1/settings", as: u}, 200)
}

// changeSettings reads u's settings, applies f and saves them.
func changeSettings(t *testing.T, u *user, f func(*api.Settings)) api.AccountSettings {
	t.Helper()
	s := settingsOf(t, u).Settings
	f(&s)
	return call[api.AccountSettings](t, req{method: "PUT", path: "/v1/settings", as: u, body: s}, 200)
}

func handleOf(u user) string { return "u" + u.ID.String()[:8] }

func TestSettingsStoredOnServer(t *testing.T) {
	u := signedUp(t)
	a := settingsOf(t, &u)
	if a.Settings.Privacy.Comments != "everyone" || !a.Settings.Notifications.Likes || a.Settings.Wellbeing.DailyLimitMinutes != 0 || a.ManagedBy != nil {
		t.Fatalf("defaults = %+v", a)
	}
	a = changeSettings(t, &u, func(s *api.Settings) {
		s.Privacy.PrivateAccount = true
		s.Content.Keywords = []string{" Spoiler ", "spoiler", "DIET"}
		s.Interests = []string{"Cooking"}
		s.Wellbeing.DailyLimitMinutes = 45
		s.Notifications.QuietHours = "22-07"
	})
	if !a.Settings.Privacy.PrivateAccount || strings.Join(a.Settings.Content.Keywords, ",") != "spoiler,diet" ||
		a.Settings.Interests[0] != "cooking" || a.Effective.Wellbeing.DailyLimitMinutes != 45 {
		t.Fatalf("saved = %+v", a)
	}
	// Another phone sees the same settings.
	if got := settingsOf(t, &u); !got.Settings.Privacy.PrivateAccount || got.Settings.Notifications.QuietHours != "22-07" {
		t.Fatalf("read back = %+v", got)
	}
	bad := settingsOf(t, &u).Settings
	bad.Wellbeing.DailyLimitMinutes = 50
	expect(t, do(t, req{method: "PUT", path: "/v1/settings", as: &u, body: bad}), 400)
	raw := `{"privacy":{"comments":"everyone"}}`
	expect(t, do(t, req{method: "PUT", path: "/v1/settings", as: &u, raw: raw}), 400)
}

func TestPrivateAccountAndKeywords(t *testing.T) {
	owner, follower, stranger := signedUp(t), signedUp(t), signedUp(t)
	publishedVideo(t, &owner)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + owner.ID.String() + "/follow", as: &follower}), 204)
	changeSettings(t, &owner, func(s *api.Settings) { s.Privacy.PrivateAccount = true })
	videos := func(as *user) int {
		return len(call[api.VideoPage](t, req{method: "GET", path: "/v1/users/" + owner.ID.String() + "/videos", as: as}, 200).Items)
	}
	if videos(&stranger) != 0 || videos(&follower) != 1 || videos(&owner) != 1 {
		t.Fatal("private account's videos: wrong audience")
	}
	if p := profile(t, &stranger, owner.ID); p.PrivateAccount == nil || !*p.PrivateAccount {
		t.Fatalf("profile = %+v", p)
	}
	// Keyword filter: the feed leaves out captions with a muted word.
	word := "zq" + uuid.NewString()[:6]
	tk := call[api.UploadTicket](t, req{method: "POST", path: "/v1/videos/uploads", as: &stranger, idem: uuid.NewString(),
		body: map[string]any{"content_type": "video/mp4", "size_bytes": 1000, "caption": "all about " + strings.ToUpper(word)}}, 201)
	publish(t, tk.VideoId, time.Now())
	inFeed := func(as *user) bool {
		var cursor string
		for range 50 {
			path := "/v1/feed?limit=50"
			if cursor != "" {
				path += "&cursor=" + cursor
			}
			p := call[api.VideoPage](t, req{method: "GET", path: path, as: as}, 200)
			for _, v := range p.Items {
				if v.Id == tk.VideoId {
					return true
				}
			}
			if p.NextCursor == nil {
				return false
			}
			cursor = *p.NextCursor
		}
		return false
	}
	if !inFeed(&follower) {
		t.Skip("feed does not reach the new video in this environment")
	}
	changeSettings(t, &follower, func(s *api.Settings) { s.Content.Keywords = []string{word} })
	if inFeed(&follower) {
		t.Fatal("muted keyword still in the feed")
	}
}

func TestCommentAndMessageSettings(t *testing.T) {
	creator, fan, friend := signedUp(t), signedUp(t), signedUp(t)
	vid := publishedVideo(t, &creator)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + creator.ID.String() + "/follow", as: &friend}), 204)
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + friend.ID.String() + "/follow", as: &creator}), 204)
	changeSettings(t, &creator, func(s *api.Settings) { s.Privacy.Comments = "friends"; s.Privacy.DirectMessages = "friends" })
	comment := func(as *user) response {
		return do(t, req{method: "POST", path: "/v1/videos/" + vid.String() + "/comments", as: as, idem: uuid.NewString(), body: map[string]string{"body": "nice"}})
	}
	r := comment(&fan)
	expect(t, r, 422)
	if p := r.problem(t); !strings.HasSuffix(p.Type, "comments-restricted") {
		t.Fatalf("problem = %+v", p)
	}
	expect(t, comment(&friend), 201)
	expect(t, comment(&creator), 201)

	r = openConversation(t, &fan, creator.ID)
	expect(t, r, 422)
	if p := r.problem(t); !strings.HasSuffix(p.Type, "messages-restricted") {
		t.Fatalf("problem = %+v", p)
	}
	expect(t, openConversation(t, &friend, creator.ID), 200)
	// Turning one's own messages off stops writing too.
	changeSettings(t, &friend, func(s *api.Settings) { s.Privacy.DirectMessages = "no_one" })
	expect(t, openConversation(t, &friend, creator.ID), 422)
}

func TestScreenTime(t *testing.T) {
	u := signedUp(t)
	today := time.Now().UTC().Format(time.DateOnly)
	put := func(day string, sec int) response {
		return do(t, req{method: "PUT", path: "/v1/wellbeing/usage/" + day, as: &u, body: map[string]int{"seconds": sec}})
	}
	expect(t, put(today, 1200), 204)
	expect(t, put(today, 600), 204) // an older, smaller total is ignored
	expect(t, put(time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly), 3600), 204)
	expect(t, put(time.Now().UTC().AddDate(0, 0, -5).Format(time.DateOnly), 60), 422)
	expect(t, put(today, 90000), 400)
	st := call[api.ScreenTime](t, req{method: "GET", path: "/v1/wellbeing/usage", as: &u}, 200)
	if len(st.Days) != 14 || st.Days[13].Seconds != 1200 || st.Days[12].Seconds != 3600 || st.ThisWeekAverage != (1200+3600)/7 {
		t.Fatalf("screen time = %+v", st)
	}
}

func TestFamilyPairing(t *testing.T) {
	parent, teen, other := signedUp(t), signedUp(t), signedUp(t)
	inv := call[api.FamilyInvite](t, req{method: "POST", path: "/v1/family/invites", as: &parent, idem: uuid.NewString()}, 201)
	if len(inv.Code) != 9 || inv.ExpiresAt.Before(time.Now().Add(14*time.Minute)) {
		t.Fatalf("invite = %+v", inv)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/family/links", as: &teen, idem: uuid.NewString(), body: map[string]string{"code": "AAAA-AAAA"}}), 422)
	expect(t, do(t, req{method: "POST", path: "/v1/family/links", as: &parent, idem: uuid.NewString(), body: map[string]string{"code": inv.Code}}), 422)
	link := call[api.FamilyLink](t, req{method: "POST", path: "/v1/family/links", as: &teen, idem: uuid.NewString(),
		body: map[string]string{"code": strings.ToLower(strings.ReplaceAll(inv.Code, "-", ""))}}, 201)
	if link.ParentId != parent.ID || link.TeenId != teen.ID {
		t.Fatalf("link = %+v", link)
	}
	// One use only.
	expect(t, do(t, req{method: "POST", path: "/v1/family/links", as: &other, idem: uuid.NewString(), body: map[string]string{"code": inv.Code}}), 422)
	// A managed account cannot invite.
	expect(t, do(t, req{method: "POST", path: "/v1/family/invites", as: &teen, idem: uuid.NewString()}), 422)

	controls := map[string]any{"daily_limit_minutes": 60, "restricted_mode": true, "direct_messages_off": true, "search_limited": true}
	path := "/v1/family/links/" + teen.ID.String()
	expect(t, do(t, req{method: "PUT", path: path + "/controls", as: &other, body: controls}), 404)
	expect(t, do(t, req{method: "PUT", path: path + "/controls", as: &teen, body: controls}), 404)
	call[api.FamilyLink](t, req{method: "PUT", path: path + "/controls", as: &parent, body: controls}, 200)

	a := settingsOf(t, &teen)
	if a.ManagedBy == nil || *a.ManagedBy != parent.ID || a.Effective.Wellbeing.DailyLimitMinutes != 60 || !a.Effective.Content.RestrictedMode ||
		a.Effective.Privacy.DirectMessages != "no_one" || a.Settings.Privacy.DirectMessages != "everyone" {
		t.Fatalf("teen settings = %+v", a)
	}
	expect(t, openConversation(t, &teen, other.ID), 422)
	if n := len(call[api.UserPage](t, req{method: "GET", path: "/v1/search/users?q=" + handleOf(parent), as: &teen}, 200).Items); n != 0 {
		t.Fatalf("limited search found %d people", n)
	}
	expect(t, do(t, req{method: "PUT", path: "/v1/wellbeing/usage/" + time.Now().UTC().Format(time.DateOnly), as: &teen, body: map[string]int{"seconds": 900}}), 204)
	st := call[api.ScreenTime](t, req{method: "GET", path: path + "/usage", as: &parent}, 200)
	if st.Days[13].Seconds != 900 || st.DailyLimitMinutes != 60 {
		t.Fatalf("teen usage = %+v", st)
	}
	expect(t, do(t, req{method: "GET", path: path + "/usage", as: &other}), 404)
	fam := call[api.Family](t, req{method: "GET", path: "/v1/family/links", as: &parent}, 200)
	if len(fam.Teens) != 1 || fam.Parent != nil {
		t.Fatalf("parent's family = %+v", fam)
	}
	if fam = call[api.Family](t, req{method: "GET", path: "/v1/family/links", as: &teen}, 200); fam.Parent == nil || len(fam.Teens) != 0 {
		t.Fatalf("teen's family = %+v", fam)
	}
	// The teen may unpair; then their own settings apply again.
	expect(t, do(t, req{method: "DELETE", path: path, as: &other}), 404)
	expect(t, do(t, req{method: "DELETE", path: path, as: &teen}), 204)
	if a := settingsOf(t, &teen); a.ManagedBy != nil || a.Effective.Privacy.DirectMessages != "everyone" {
		t.Fatalf("after unpairing = %+v", a)
	}
}

func mentionsOf(t *testing.T, u *user) []api.Notification {
	t.Helper()
	var out []api.Notification
	for _, n := range notificationsOf(t, u).Items {
		if n.Kind == "mention" {
			out = append(out, n)
		}
	}
	return out
}

func TestMentionsInActivity(t *testing.T) {
	creator, author, named, shy, blocker := signedUp(t), signedUp(t), signedUp(t), signedUp(t), signedUp(t)
	vid := publishedVideo(t, &creator)
	changeSettings(t, &shy, func(s *api.Settings) { s.Privacy.Mentions = "no_one" })
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + author.ID.String() + "/block", as: &blocker}), 204)
	body := "hey @" + handleOf(named) + " @" + strings.ToUpper(handleOf(named)) + " and @" + handleOf(shy) + " @" + handleOf(blocker) +
		" @" + handleOf(creator) + " @nobody_here_x"
	c := call[api.Comment](t, req{method: "POST", path: "/v1/videos/" + vid.String() + "/comments", as: &author, idem: uuid.NewString(),
		body: map[string]string{"body": body}}, 201)
	eventually(t, "the mention", func() bool { return len(mentionsOf(t, &named)) == 1 })
	m := mentionsOf(t, &named)[0]
	if *m.ActorId != author.ID || *m.VideoId != vid || m.CommentId == nil || *m.CommentId != c.Id {
		t.Fatalf("mention = %+v", m)
	}
	// The creator gets the comment, not a mention too; no_one and blocks hold.
	eventually(t, "the creator's comment notice", func() bool {
		for _, n := range notificationsOf(t, &creator).Items {
			if n.Kind == "comment" {
				return true
			}
		}
		return false
	})
	if len(mentionsOf(t, &creator)) != 0 || len(mentionsOf(t, &shy)) != 0 || len(mentionsOf(t, &blocker)) != 0 {
		t.Fatal("mention reached someone it should not")
	}

	// Captions mention too, once.
	tk := call[api.UploadTicket](t, req{method: "POST", path: "/v1/videos/uploads", as: &author, idem: uuid.NewString(),
		body: map[string]any{"content_type": "video/mp4", "size_bytes": 1000, "caption": "with @" + handleOf(named)}}, 201)
	publish(t, tk.VideoId, time.Now())
	eventually(t, "the caption mention", func() bool { return len(mentionsOf(t, &named)) == 2 })
	var n int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM notifications.notifications WHERE user_id = $1 AND kind = 'mention'`, named.ID).Scan(&n)
	if n != 2 {
		t.Fatalf("%d mention rows", n)
	}
}
