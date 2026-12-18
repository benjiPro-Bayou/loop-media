package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/live"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// LIVE battles (ADR 0058): invite, accept, gifts score, time up, winner.
func TestLiveBattle(t *testing.T) {
	a, b, c, fan := signedUp(t), signedUp(t), signedUp(t), signedUp(t)
	sa, sb, sc := liveStream(t, &a), liveStream(t, &b), liveStream(t, &c)
	invite := func(as *user, from, to uuid.UUID, d int) response {
		return do(t, req{method: "POST", path: "/v1/live/streams/" + from.String() + "/battles", as: as, idem: uuid.NewString(),
			body: map[string]any{"opponent_stream_id": to, "duration_s": d}})
	}
	answer := func(as *user, id uuid.UUID, ans string) response {
		return do(t, req{method: "POST", path: "/v1/live/battles/" + id.String() + "/answer", as: as, body: map[string]any{"answer": ans}})
	}
	battleOf := func(as *user, s uuid.UUID) (int, api.LiveBattle) {
		r := do(t, req{method: "GET", path: "/v1/live/streams/" + s.String() + "/battle", as: as})
		var out api.LiveBattle
		if r.Status == 200 {
			r.json(t, &out)
		}
		return r.Status, out
	}

	// Refusals: someone else's stream, own stream as opponent, bad length.
	expect(t, invite(&b, sa, sb, 300), 404)
	expect(t, invite(&a, sa, sa, 300), 422)
	expect(t, invite(&a, sa, sb, 120), 400)
	if s, _ := battleOf(&fan, sa); s != 404 {
		t.Fatalf("battle before any invite: %d", s)
	}

	// Invite; a second invite involving either stream is refused.
	r := invite(&a, sa, sb, 180)
	expect(t, r, 201)
	var bt api.LiveBattle
	r.json(t, &bt)
	if bt.Status != api.LiveBattleStatusInvited || bt.Inviter.HostId != a.ID || bt.Invitee.HostId != b.ID || bt.DurationS != 180 {
		t.Fatalf("invite = %+v", bt)
	}
	expect(t, invite(&c, sc, sb, 300), 409)
	// Only the invitee accepts; the inviter cannot.
	expect(t, answer(&a, bt.Id, "accept"), 403)
	expect(t, answer(&fan, bt.Id, "accept"), 404)
	r = answer(&b, bt.Id, "accept")
	expect(t, r, 200)
	r.json(t, &bt)
	if bt.Status != api.LiveBattleStatusActive || bt.EndsAt == nil || bt.Inviter.HlsUrl == nil || bt.Invitee.HlsUrl == nil {
		t.Fatalf("accepted = %+v", bt)
	}
	expect(t, answer(&b, bt.Id, "accept"), 200) // same answer again
	expect(t, answer(&b, bt.Id, "decline"), 409)

	// Gifts during the battle count for the side they are sent to.
	buyCoins(t, &fan, pack1400ETB)
	expect(t, sendGift(t, &fan, sb, giftStar, 3), 201) // 60 coins to b
	expect(t, sendGift(t, &fan, sa, giftRose, 5), 201) // 5 coins to a
	s, view := battleOf(&fan, sa)
	if s != 200 || view.Inviter.Score != 5 || view.Invitee.Score != 60 {
		t.Fatalf("scores = %d %+v", s, view)
	}

	// Time up: b wins, and the result is shown to viewers for a while.
	svc := liveSvc(authz.StepUpPolicy{}, live.Deps{})
	if n, err := svc.FinishBattles(context.Background(), time.Now().Add(4*time.Minute)); err != nil || n < 1 {
		t.Fatalf("finish = %d %v", n, err)
	}
	s, view = battleOf(&fan, sb)
	if s != 200 || view.Status != api.LiveBattleStatusEnded || view.Winner == nil || *view.Winner != api.Invitee {
		t.Fatalf("result = %d %+v", s, view)
	}
	if n := outboxCount(t, "battle.ended", "battle_id", bt.Id.String()); n != 1 {
		t.Fatalf("battle.ended events = %d", n)
	}
	// Gifts after the end do not change the score.
	expect(t, sendGift(t, &fan, sa, giftStar, 1), 201)
	if _, view = battleOf(&fan, sa); view.Inviter.Score != 5 {
		t.Fatalf("score after end = %d", view.Inviter.Score)
	}

	// A new invite can be declined, or cancelled by the inviter.
	r = invite(&c, sc, sa, 60)
	expect(t, r, 201)
	r.json(t, &bt)
	expect(t, answer(&a, bt.Id, "decline"), 200)
	r = invite(&c, sc, sa, 60)
	expect(t, r, 201)
	r.json(t, &bt)
	expect(t, answer(&c, bt.Id, "cancel"), 200)
	// An unanswered invite expires.
	r = invite(&c, sc, sb, 60)
	expect(t, r, 201)
	r.json(t, &bt)
	if _, err := svc.FinishBattles(context.Background(), time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	expect(t, answer(&b, bt.Id, "accept"), 409)
}
