package integration

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
)

// For You ranking (ADR 0056): the viewer's languages and follows move
// videos up; a blocked creator's videos are left out.
func TestForYouRanking(t *testing.T) {
	en, am, blocked := signedUp(t), signedUp(t), signedUp(t)
	viewer := signedUp(t)
	upload := func(u *user, caption string) uuid.UUID {
		tk := call[api.UploadTicket](t, req{method: "POST", path: "/v1/videos/uploads", as: u, idem: uuid.NewString(),
			body: map[string]any{"content_type": "video/mp4", "size_bytes": 1000, "caption": caption}}, 201)
		publish(t, tk.VideoId, time.Now())
		return tk.VideoId
	}
	english := upload(&en, "Coffee ceremony in Addis Ababa today")
	amharic := upload(&am, "የቡና ሥነ ሥርዓት በአዲስ አበባ ዛሬ")
	hidden := upload(&blocked, "You should not see this one")
	expect(t, do(t, req{method: "PUT", path: "/v1/users/" + blocked.ID.String() + "/block", as: &viewer}), 204)

	pos := func() map[uuid.UUID]int {
		out := map[uuid.UUID]int{}
		cursor, n := "", 0
		for range 100 {
			path := "/v1/feed?limit=50"
			if cursor != "" {
				path += "&cursor=" + cursor
			}
			p := call[api.VideoPage](t, req{method: "GET", path: path, as: &viewer}, 200)
			for _, v := range p.Items {
				if v.Promotion == nil {
					out[v.Id] = n
					n++
				}
			}
			_, a := out[english]
			_, b := out[amharic]
			if p.NextCursor == nil || (a && b) {
				break
			}
			cursor = *p.NextCursor
		}
		return out
	}
	changeSettings(t, &viewer, func(s *api.Settings) { s.Content.Languages = &[]api.ContentSettingsLanguages{api.Am} })
	got := pos()
	if _, ok := got[hidden]; ok {
		t.Fatal("blocked creator's video in For You")
	}
	pa, okA := got[amharic]
	pe, okE := got[english]
	if !okA || !okE {
		t.Fatalf("videos missing: amharic %v english %v", okA, okE)
	}
	if pa > pe {
		t.Fatalf("Amharic viewer: Amharic video at %d after English at %d", pa, pe)
	}
	changeSettings(t, &viewer, func(s *api.Settings) { s.Content.Languages = &[]api.ContentSettingsLanguages{api.En} })
	got = pos()
	if got[english] > got[amharic] {
		t.Fatalf("English viewer: English video at %d after Amharic at %d", got[english], got[amharic])
	}
	// Unknown languages are refused.
	s := settingsOf(t, &viewer).Settings
	raw := map[string]any{"privacy": s.Privacy, "notifications": s.Notifications, "wellbeing": s.Wellbeing, "interests": s.Interests,
		"content": map[string]any{"restricted_mode": false, "keywords": []string{}, "topics": map[string]int{}, "languages": []string{"xx"}}}
	expect(t, do(t, req{method: "PUT", path: "/v1/settings", as: &viewer, body: raw}), 400)
}
