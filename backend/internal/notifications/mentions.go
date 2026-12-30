package notifications

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/users"
)

// KindMention is an @mention of the user in a comment or a caption.
const KindMention = "mention"

// MaxMentions is how many people one comment or caption can notify.
const MaxMentions = 20

// mentionFresh is how old a video.published event may be and still notify
// mentions: replays for the search index must not repeat old mentions.
const mentionFresh = 24 * time.Hour

// Audience lets the module apply users' settings and blocks (ADR 0042).
// A zero Audience notifies no mentions and applies no settings.
type Audience struct {
	Settings users.SettingsFunc
	Follows  users.FollowsFunc
	Blocked  func(ctx context.Context, a, b uuid.UUID) (bool, error)
	Handles  func(ctx context.Context, handles []string) (map[string]uuid.UUID, error)
	// PostFollowers lists who asked to hear about creator's posts (ADR 0067).
	PostFollowers func(ctx context.Context, creator uuid.UUID, friendsOnly bool) ([]uuid.UUID, error)
}

// WithAudience turns on @mentions and settings checks.
func WithAudience(a Audience) Option { return func(s *service) { s.aud = a } }

var mentionRe = regexp.MustCompile(`(?:^|[^a-z0-9._@])@([a-z0-9._]+)`)

// Mentions returns the distinct handles mentioned in text, in order, at
// most MaxMentions.
func Mentions(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range mentionRe.FindAllStringSubmatch(strings.ToLower(text), -1) {
		h := strings.TrimRight(m[1], ".")
		if len(h) < 3 || len(h) > 30 || seen[h] {
			continue
		}
		seen[h] = true
		out = append(out, h)
		if len(out) == MaxMentions {
			break
		}
	}
	return out
}

// mention is one notification for one mentioned user.
type mention struct {
	ID      uuid.UUID // derived from the event and the user: idempotent
	UserID  uuid.UUID
	ActorID uuid.UUID
	VideoID uuid.UUID
	Comment uuid.UUID
}

// mentioned works out who an event mentions and may be told: not the actor,
// not the video's creator for a comment (they get the comment) or whoever
// it replies to (they get the reply), nobody
// blocked either way, and only people whose mention setting lets the actor
// reach them.
func (a Audience) mentioned(ctx context.Context, id uuid.UUID, subject string, p payload, now time.Time) ([]mention, error) {
	if a.Handles == nil {
		return nil, nil
	}
	var text string
	var actor, skip uuid.UUID
	switch subject {
	case events.SubjectCommentCreated:
		text, actor, skip = p.Body, p.AuthorID, p.CreatorID
	case events.SubjectVideoPublished:
		if !p.freshPost(now) {
			return nil, nil
		}
		text, actor = p.Caption, p.CreatorID
	default:
		return nil, nil
	}
	handles := Mentions(text)
	if len(handles) == 0 || actor == uuid.Nil {
		return nil, nil
	}
	ids, err := a.Handles(ctx, handles)
	if err != nil {
		return nil, err
	}
	var out []mention
	for _, h := range handles {
		to, ok := ids[h]
		if !ok || to == actor || to == skip || to == p.ParentAuthorID {
			continue
		}
		if a.Blocked != nil {
			b, err := a.Blocked(ctx, actor, to)
			if err != nil {
				return nil, err
			}
			if b {
				continue
			}
		}
		if a.Settings != nil {
			s, err := a.Settings(ctx, to)
			if err != nil {
				return nil, err
			}
			ok, err := users.Reaches(ctx, s.Privacy.Mentions, to, actor, a.Follows)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		out = append(out, mention{ID: uuid.NewSHA1(id, to[:]), UserID: to, ActorID: actor, VideoID: p.VideoID, Comment: p.CommentID})
	}
	return out, nil
}

// freshPost says whether a video.published event is a new video others may
// watch, not a replay or an edit.
func (p payload) freshPost(now time.Time) bool {
	return p.PublishedAt != nil && now.Sub(*p.PublishedAt) <= mentionFresh && !p.Update && p.Audience != "only_me"
}

// postFollowers works out who hears about a new video: those who asked to,
// except people its caption mentions, who hear that instead.
func (a Audience) postFollowers(ctx context.Context, subject string, p payload, mentioned []mention, now time.Time) ([]mention, error) {
	if a.PostFollowers == nil || subject != events.SubjectVideoPublished || !p.freshPost(now) {
		return nil, nil
	}
	ids, err := a.PostFollowers(ctx, p.CreatorID, p.Audience == "friends")
	if err != nil {
		return nil, err
	}
	var out []mention
	for _, to := range ids {
		if slices.ContainsFunc(mentioned, func(m mention) bool { return m.UserID == to }) {
			continue
		}
		// From the video, not the event: a video held and released, or taken
		// down and restored, is announced once.
		out = append(out, mention{ID: uuid.NewSHA1(p.VideoID, append([]byte("post"), to[:]...)), UserID: to, ActorID: p.CreatorID, VideoID: p.VideoID})
	}
	return out, nil
}

// wants says whether user has a kind of push switched on.
func (a Audience) wants(ctx context.Context, user uuid.UUID, kind string) (bool, error) {
	if a.Settings == nil {
		return true, nil
	}
	s, err := a.Settings(ctx, user)
	if err != nil {
		return false, err
	}
	n := s.Notifications
	switch kind {
	case KindLike:
		return n.Likes, nil
	case KindComment, KindCommentReply:
		return n.Comments, nil
	case KindFollow, KindFollowRequest, KindFollowAccepted:
		return n.NewFollowers, nil
	case KindMention:
		return n.Mentions, nil
	}
	return true, nil
}
