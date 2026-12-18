package feed

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/content"
)

func TestCaptionScript(t *testing.T) {
	for caption, want := range map[string]Script{
		"ሰላም ለሁላችሁ! #ቡና":             ScriptEthiopic,
		"Coffee ceremony in Addis #buna": ScriptLatin,
		"ቡና time ☕ እንጠጣ":                ScriptEthiopic, // 6 Ethiopic vs 4 Latin letters
		"🔥🔥":                             ScriptUnknown,
		"Привет всем":                    ScriptOther,
		"":                               ScriptUnknown,
	} {
		if got := CaptionScript(caption); got != want {
			t.Errorf("CaptionScript(%q) = %q, want %q", caption, got, want)
		}
	}
}

func TestDefaultLanguages(t *testing.T) {
	if got := scriptsFor(DefaultLanguages("ET")); !slices.Equal(got, []Script{ScriptEthiopic, ScriptLatin}) {
		t.Fatalf("ET scripts = %v", got)
	}
	if got := scriptsFor(DefaultLanguages("")); !slices.Equal(got, []Script{ScriptLatin}) {
		t.Fatalf("default scripts = %v", got)
	}
}

func video(creator uuid.UUID, caption string, published time.Time) content.Video {
	return content.Video{ID: uuid.New(), CreatorID: creator, Caption: caption, PublishedAt: &published, State: content.StatePublished,
		Media: &content.Media{DurationMS: 10000}}
}

func TestScoreSignals(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	v := Viewer{ID: uuid.New()}
	c := uuid.New()
	fresh := video(c, "hello world", now.Add(-time.Hour))
	old := fresh
	old.PublishedAt = ptr(now.Add(-72 * time.Hour))
	base := Score(fresh, Signals{}, v, now)
	if Score(old, Signals{}, v, now) >= base {
		t.Fatal("an older video should score lower")
	}
	if Score(fresh, Signals{Likes: 50, Comments: 10}, v, now) <= base {
		t.Fatal("engagement should raise the score")
	}
	watched := Score(fresh, Signals{Views: 10, WatchedMS: 10 * 9000}, v, now)
	skipped := Score(fresh, Signals{Views: 10, WatchedMS: 10 * 1000}, v, now)
	if watched <= skipped {
		t.Fatal("watched-through should beat skipped")
	}
	f := v
	f.Following = map[uuid.UUID]bool{c: true}
	if Score(fresh, Signals{}, f, now) <= base {
		t.Fatal("following should raise the score")
	}
	s := v
	s.Seen = map[uuid.UUID]bool{fresh.ID: true}
	if Score(fresh, Signals{}, s, now) >= base*0.3 {
		t.Fatal("seen should drop the score")
	}
}

func TestScoreLanguageAndTopics(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	am := Viewer{ID: uuid.New(), Scripts: []Script{ScriptEthiopic}}
	amharic := video(uuid.New(), "የቡና ሥነ ሥርዓት በአዲስ አበባ", now.Add(-time.Hour))
	english := video(uuid.New(), "Coffee ceremony in Addis Ababa", now.Add(-time.Hour))
	// Same video id gives the same jitter, so compare like for like.
	english.ID = amharic.ID
	if Score(amharic, Signals{}, am, now) <= Score(english, Signals{}, am, now)*2 {
		t.Fatal("an Amharic viewer should get Amharic captions well ahead")
	}
	food := video(uuid.New(), "Best #food in town", now.Add(-time.Hour))
	plain := Viewer{ID: uuid.New()}
	more := plain
	more.Topics = map[string]int{"food & cooking": 3}
	less := plain
	less.Topics = map[string]int{"food & cooking": 1}
	in := plain
	in.Interests = []string{"food"}
	b := Score(food, Signals{}, plain, now)
	if Score(food, Signals{}, more, now) <= b || Score(food, Signals{}, less, now) >= b || Score(food, Signals{}, in, now) <= b {
		t.Fatal("topic levels and interests should move the score")
	}
}

func TestRankSpreadsCreatorsAndDropsBlocked(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	a, b, blocked := uuid.New(), uuid.New(), uuid.New()
	var vids []content.Video
	sigs := map[uuid.UUID]Signals{}
	for i := range 4 {
		v := video(a, "a", now.Add(-time.Duration(i)*time.Minute))
		sigs[v.ID] = Signals{Likes: 1000}
		vids = append(vids, v)
	}
	vids = append(vids, video(b, "b", now.Add(-48*time.Hour)), video(b, "b", now.Add(-49*time.Hour)), video(blocked, "x", now))
	v := Viewer{ID: uuid.New(), Blocked: map[uuid.UUID]bool{blocked: true}}
	got := Rank(vids, sigs, v, now)
	if len(got) != 6 {
		t.Fatalf("ranked %d, want 6 (blocked left out)", len(got))
	}
	for i := 1; i < 4; i++ {
		if got[i].CreatorID == got[i-1].CreatorID && got[i].CreatorID == a {
			t.Fatalf("creator a twice in a row at %d while b had videos left", i)
		}
	}
	// Same input, same order (pages of one scroll must agree).
	again := Rank(vids, sigs, v, now)
	for i := range got {
		if got[i].ID != again[i].ID {
			t.Fatal("rank is not deterministic")
		}
	}
}

func TestCursorRoundTrip(t *testing.T) {
	c, err := decode(encode(cursor{AsOf: 1766059200000, Offset: 20}))
	if err != nil || c.AsOf != 1766059200000 || c.Offset != 20 || c.After != nil {
		t.Fatalf("ranked cursor = %+v, %v", c, err)
	}
	legacy := "eyJ0IjoiMjAyNi0xMi0xOFQxMjowMDowMFoiLCJpZCI6IjAxOTMwMDAwLTAwMDAtNzAwMC04MDAwLTAwMDAwMDAwMDAwMSJ9"
	c, err = decode(&legacy)
	if err != nil || c.After == nil {
		t.Fatalf("legacy cursor = %+v, %v", c, err)
	}
	bad := "not-a-cursor"
	if _, err := decode(&bad); err == nil {
		t.Fatal("bad cursor accepted")
	}
}

func ptr[T any](v T) *T { return &v }

func TestRankPinsOwnNewPost(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	me := uuid.New()
	other := video(uuid.New(), "popular", now.Add(-time.Minute))
	mine := video(me, "my new post", now.Add(-5*time.Minute))
	old := video(me, "my old post", now.Add(-time.Hour))
	sigs := map[uuid.UUID]Signals{other.ID: {Likes: 5000}, old.ID: {Likes: 5000}}
	got := Rank([]content.Video{other, old, mine}, sigs, Viewer{ID: me}, now)
	if got[0].ID != mine.ID {
		t.Fatalf("own new post at %v", got)
	}
}
