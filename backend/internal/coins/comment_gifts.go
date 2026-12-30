package coins

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/benjipro-bayou/loop-media/backend/internal/coins/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Comment gifts (ADR 0060). A creator rewards a comment on their own
// video: the coins leave the creator's wallet and the comment's author
// earns diamonds exactly as a LIVE creator does (ADR 0035), with the same
// hold, claw-back and payouts.

// MinReceiverAge is the youngest age that may receive gifts (R2-6).
const MinReceiverAge = 18

// GiftedComment is the comment a gift is for.
type GiftedComment struct {
	AuthorID, VideoID uuid.UUID
	// VideoCreatorID made the video the comment is on.
	VideoCreatorID uuid.UUID
}

// CommentGifting is what comment gifts need from other modules.
type CommentGifting struct {
	// Comment returns a comment the caller can see, or a 404.
	Comment func(ctx context.Context, id uuid.UUID) (GiftedComment, error)
	// Age is a user's age in whole years; ok is false when they gave no
	// date of birth.
	Age func(ctx context.Context, user uuid.UUID) (years int, ok bool, err error)
}

// WithCommentGifts lets creators send gifts for comments.
func WithCommentGifts(c CommentGifting) Option { return func(sv *service) { sv.comments = &c } }

// CommentGifts sums the gifts on one comment.
type CommentGifts struct {
	Count, Coins int64
	// Name and Icon are the most valuable gift's.
	Name, Icon string
}

func (s *service) GiftComment(ctx context.Context, commentID, giftID uuid.UUID, count int) (GiftSend, error) {
	p, err := authz.FromContext(ctx)
	if err != nil {
		return GiftSend{}, err
	}
	if err := checkCount(count); err != nil {
		return GiftSend{}, err
	}
	if s.comments == nil {
		return GiftSend{}, httpx.Unprocessable("gifts-unavailable", "Gifts are not available", "this server can't check who may receive gifts")
	}
	c, err := s.comments.Comment(ctx, commentID)
	if err != nil {
		return GiftSend{}, err
	}
	if c.VideoCreatorID != p.UserID {
		return GiftSend{}, httpx.Forbidden("only the video's creator can send gifts for its comments")
	}
	if c.AuthorID == p.UserID {
		return GiftSend{}, httpx.Unprocessable("gift-to-self", "You can't send yourself a gift", "gifts are for other people's comments")
	}
	g, err := s.giftOnSale(ctx, giftID)
	if err != nil {
		return GiftSend{}, err
	}
	age, ok, err := s.comments.Age(ctx, c.AuthorID)
	if err != nil {
		return GiftSend{}, err
	}
	if !ok || age < MinReceiverAge {
		// One answer for both, so nobody's age is given away.
		return GiftSend{}, httpx.Unprocessable("gift-not-receivable", "This person can't receive gifts",
			"gifts are only for people who have confirmed on their account that they are 18 or older")
	}
	id := func(u uuid.UUID) uuid.NullUUID { return uuid.NullUUID{UUID: u, Valid: true} }
	return s.spend(ctx, p.UserID, giftTarget{to: c.AuthorID, video: id(c.VideoID), comment: id(commentID)}, g, count,
		func(tx pgx.Tx, send store.CoinsGiftSend) error {
			_, err := events.Write(ctx, tx, events.Event{Subject: events.SubjectCommentGifted, Payload: map[string]any{
				"gift_send_id": send.ID, "comment_id": commentID, "video_id": c.VideoID, "author_id": c.AuthorID, "creator_id": p.UserID, "gift": g.Name,
			}})
			return err
		})
}

func (s *service) CommentGifts(ctx context.Context, comments []uuid.UUID) (map[uuid.UUID]CommentGifts, error) {
	out := map[uuid.UUID]CommentGifts{}
	if len(comments) == 0 {
		return out, nil
	}
	rows, err := s.q.CommentGiftTotals(ctx, comments)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.CommentID] = CommentGifts{Count: r.Count, Coins: r.Coins, Name: r.Name, Icon: r.Icon}
	}
	return out, nil
}
