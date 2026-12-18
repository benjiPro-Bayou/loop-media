package api

import (
	"context"

	"github.com/benjipro-bayou/loop-media/backend/internal/live"
)

// LIVE battles (ADR 0058).

func battleSide(s live.BattleSide) LiveBattleSide {
	out := LiveBattleSide{StreamId: s.StreamID, HostId: s.HostID, Score: s.Score}
	if s.HLSURL != "" {
		u := s.HLSURL
		out.HlsUrl = &u
	}
	return out
}

func battleOut(b live.Battle) LiveBattle {
	out := LiveBattle{Id: b.ID, Status: LiveBattleStatus(b.Status), DurationS: b.DurationS, Inviter: battleSide(b.Inviter), Invitee: battleSide(b.Invitee),
		CreatedAt: b.CreatedAt, StartedAt: b.StartedAt, EndsAt: b.EndsAt, EndedAt: b.EndedAt}
	if b.Winner != "" {
		w := LiveBattleWinner(b.Winner)
		out.Winner = &w
	}
	return out
}

func (h *Handlers) InviteLiveBattle(ctx context.Context, req InviteLiveBattleRequestObject) (InviteLiveBattleResponseObject, error) {
	d := 0
	if req.Body.DurationS != nil {
		d = int(*req.Body.DurationS)
	}
	b, err := h.S.Live.InviteBattle(ctx, req.StreamId, req.Body.OpponentStreamId, d)
	if err != nil {
		return nil, err
	}
	return InviteLiveBattle201JSONResponse(battleOut(b)), nil
}

func (h *Handlers) AnswerLiveBattle(ctx context.Context, req AnswerLiveBattleRequestObject) (AnswerLiveBattleResponseObject, error) {
	b, err := h.S.Live.AnswerBattle(ctx, req.BattleId, string(req.Body.Answer))
	if err != nil {
		return nil, err
	}
	return AnswerLiveBattle200JSONResponse(battleOut(b)), nil
}

func (h *Handlers) GetLiveBattle(ctx context.Context, req GetLiveBattleRequestObject) (GetLiveBattleResponseObject, error) {
	b, err := h.S.Live.StreamBattle(ctx, req.StreamId)
	if err != nil {
		return nil, err
	}
	return GetLiveBattle200JSONResponse(battleOut(b)), nil
}
