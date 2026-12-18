package feed

import (
	"cmp"
	"encoding/binary"
	"hash/fnv"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/content"
)

// Ranking weights for the For You feed (ADR 0056). They are plain numbers
// on purpose: a first ranking that staff can reason about, tuned from the
// launch metrics before any learned model replaces it.
const (
	// PoolWindow is how far back candidates go; older videos follow in
	// time order once the ranked pool runs out.
	PoolWindow = 30 * 24 * time.Hour
	// PoolSize caps the candidates ranked per scroll.
	PoolSize = 1500
	// SeenWindow is how far back "already watched" reaches.
	SeenWindow = 3 * 24 * time.Hour

	ageOffsetHours = 2.0  // a new video is not divided by ~0
	gravity        = 1.15 // how fast age pulls a video down
	followBoost    = 1.6
	languageBoost  = 1.4
	languageDamp   = 0.6
	interestBoost  = 1.3
	seenDamp       = 0.15
	jitterSpread   = 0.15 // ±15 %, the same all day for one viewer
	// OwnPostPin is how long a viewer's own new post stays pinned first.
	OwnPostPin = 10 * time.Minute
	// creatorGap is how many places apart two videos of one creator must
	// be, when there is anything else to show.
	creatorGap = 3
)

// topicLevel is the factor for a topic level (1 less, 2 default, 3 more).
var topicLevel = map[int]float64{1: 0.4, 2: 1, 3: 1.6}

// Signals are a video's counts as of the scroll's start time.
type Signals struct {
	Likes, Comments, Saves, Views int64
	WatchedMS                     int64
}

// Viewer is what ranking knows about the person scrolling.
type Viewer struct {
	ID        uuid.UUID
	Following map[uuid.UUID]bool
	Seen      map[uuid.UUID]bool
	Blocked   map[uuid.UUID]bool
	Scripts   []Script
	Interests []string       // lowercase
	Topics    map[string]int // lowercase topic -> level
}

// Score is a video's For You score for v at asOf. Higher ranks first.
func Score(vid content.Video, sig Signals, v Viewer, asOf time.Time) float64 {
	age := 0.0
	if vid.PublishedAt != nil {
		age = max(asOf.Sub(*vid.PublishedAt).Hours(), 0)
	}
	// Engagement: comments and saves say more than a like; a view a little.
	eng := float64(sig.Likes) + 2*float64(sig.Comments) + 3*float64(sig.Saves) + 0.1*float64(sig.Views)
	s := 1 + math.Log1p(eng)
	// Watch quality: average share of the video watched, once there are
	// enough views to mean anything.
	if vid.Media != nil && vid.Media.DurationMS > 0 && sig.Views >= 5 {
		share := float64(sig.WatchedMS) / float64(sig.Views) / float64(vid.Media.DurationMS)
		s *= 0.5 + min(share, 1.5)
	}
	s /= math.Pow(age+ageOffsetHours, gravity)
	if v.Following[vid.CreatorID] {
		s *= followBoost
	}
	if len(v.Scripts) > 0 {
		switch sc := CaptionScript(vid.Caption); {
		case sc == ScriptUnknown:
		case slices.Contains(v.Scripts, sc):
			s *= languageBoost
		default:
			s *= languageDamp
		}
	}
	words := captionWords(vid.Caption)
	for _, in := range v.Interests {
		if matches(words, in) {
			s *= interestBoost
			break
		}
	}
	for topic, lvl := range v.Topics {
		if f, ok := topicLevel[lvl]; ok && f != 1 && matches(words, topic) {
			s *= f
		}
	}
	// A creator's own video is not "already watched" for them: their new
	// post shows near the top of their next scroll.
	if v.Seen[vid.ID] && vid.CreatorID != v.ID {
		s *= seenDamp
	}
	return s * jitter(v.ID, vid.ID, asOf)
}

// jitter is a small factor, fixed for one viewer, video and day, so that
// two viewers do not see exactly the same order and a viewer's order does
// not change between pages.
func jitter(viewer, video uuid.UUID, asOf time.Time) float64 {
	var buf [40]byte
	copy(buf[:16], viewer[:])
	copy(buf[16:32], video[:])
	binary.BigEndian.PutUint64(buf[32:], uint64(asOf.UTC().Unix()/86400)) // #nosec G115 -- times after 1970
	h := fnv.New64a()
	_, _ = h.Write(buf[:]) // hash writes never fail
	u := float64(h.Sum64()>>11) / float64(1<<53) // [0, 1)
	return 1 - jitterSpread + 2*jitterSpread*u
}

// Rank orders vids for v: by score, then spread so one creator does not
// fill the screen. Videos from blocked users are left out.
func Rank(vids []content.Video, sigs map[uuid.UUID]Signals, v Viewer, asOf time.Time) []content.Video {
	type scored struct {
		vid   content.Video
		score float64
	}
	all := make([]scored, 0, len(vids))
	for _, vid := range vids {
		if v.Blocked[vid.CreatorID] {
			continue
		}
		all = append(all, scored{vid, Score(vid, sigs[vid.ID], v, asOf)})
	}
	// The viewer's own posts from the last OwnPostPin go first: a creator
	// sees what they just posted at the top of their next scroll.
	for i := range all {
		if p := all[i].vid.PublishedAt; all[i].vid.CreatorID == v.ID && p != nil && asOf.Sub(*p) < OwnPostPin {
			all[i].score = 1e6 + (OwnPostPin - asOf.Sub(*p)).Seconds() // newest first
		}
	}
	slices.SortStableFunc(all, func(a, b scored) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		return strings.Compare(a.vid.ID.String(), b.vid.ID.String())
	})
	// Greedy spread: take the best video whose creator is not among the
	// last creatorGap-1 placed; failing that, not the last one; failing
	// that, the best left.
	out := make([]content.Video, 0, len(all))
	for len(all) > 0 {
		pick := 0
	gaps:
		for gap := creatorGap - 1; gap > 0; gap-- {
			for i, c := range all {
				if i > 50 { // do not scan the whole pool for one slot
					break
				}
				if !recent(out, c.vid.CreatorID, gap) {
					pick = i
					break gaps
				}
			}
		}
		out = append(out, all[pick].vid)
		all = slices.Delete(all, pick, pick+1)
	}
	return out
}

func recent(out []content.Video, creator uuid.UUID, gap int) bool {
	for i := len(out) - 1; i >= 0 && i >= len(out)-gap; i-- {
		if out[i].CreatorID == creator {
			return true
		}
	}
	return false
}

// captionWords returns the lowercase words and hashtags of a caption.
func captionWords(caption string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(caption), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && !unicode.IsMark(r)
	}) {
		out[w] = true
	}
	return out
}

// matches reports whether any word of topic (e.g. "food & cooking") is a
// word of the caption.
func matches(words map[string]bool, topic string) bool {
	for _, w := range strings.FieldsFunc(strings.ToLower(topic), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' }) {
		if len(w) > 1 && words[w] {
			return true
		}
	}
	return false
}
