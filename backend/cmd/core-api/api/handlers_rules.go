package api

import (
	"context"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// Rules and filters (ADR 0024): automated rules, keyword lists and
// blocked link domains.

func ruleOut(r rules.Rule) Rule {
	out := Rule{Id: r.ID, Code: r.Code, Name: r.Name, Enabled: r.Enabled, Kind: RuleKind(r.Kind), ListCode: r.ListCode,
		Surfaces: make([]RuleSurface, len(r.Surfaces)), Action: RuleAction(r.Action), UpdatedAt: r.UpdatedAt,
		Hits24h: r.Hits24h, Reviewed30d: r.Reviewed30d, FpRate: r.FPRate}
	if r.ListID.Valid {
		id := r.ListID.UUID
		out.ListId = &id
	}
	for i, s := range r.Surfaces {
		out.Surfaces[i] = RuleSurface(s)
	}
	return out
}

func ruleIn(b *RuleInput) rules.RuleInput {
	in := rules.RuleInput{Name: b.Name, Enabled: b.Enabled, Kind: string(b.Kind), Action: string(b.Action), Surfaces: make([]string, len(b.Surfaces))}
	if b.ListId != nil {
		in.ListID = *b.ListId
	}
	for i, s := range b.Surfaces {
		in.Surfaces[i] = string(s)
	}
	return in
}

func listOut(l rules.KeywordList) KeywordList {
	terms := l.Terms
	if terms == nil {
		terms = []string{}
	}
	return KeywordList{Id: l.ID, Code: l.Code, Name: l.Name, Terms: terms, UpdatedAt: l.UpdatedAt}
}

func domainOut(d rules.BlockedDomain) BlockedDomain {
	return BlockedDomain{Id: d.ID, Domain: d.Domain, Reason: d.Reason, CreatedAt: d.CreatedAt}
}

func (h *Handlers) ListRules(ctx context.Context, _ ListRulesRequestObject) (ListRulesResponseObject, error) {
	o, err := h.S.Rules.Rules(ctx)
	if err != nil {
		return nil, err
	}
	out := ListRules200JSONResponse{Items: make([]Rule, len(o.Rules)), KeywordLists: o.KeywordLists, BlockedDomains: o.BlockedDomains}
	for i, r := range o.Rules {
		out.Items[i] = ruleOut(r)
	}
	return out, nil
}

func (h *Handlers) CreateRule(ctx context.Context, req CreateRuleRequestObject) (CreateRuleResponseObject, error) {
	r, err := h.S.Rules.CreateRule(ctx, ruleIn(req.Body))
	if err != nil {
		return nil, err
	}
	return CreateRule201JSONResponse(ruleOut(r)), nil
}

func (h *Handlers) UpdateRule(ctx context.Context, req UpdateRuleRequestObject) (UpdateRuleResponseObject, error) {
	r, err := h.S.Rules.UpdateRule(ctx, req.RuleId, ruleIn(req.Body))
	if err != nil {
		return nil, err
	}
	return UpdateRule200JSONResponse(ruleOut(r)), nil
}

func (h *Handlers) TestRules(ctx context.Context, req TestRulesRequestObject) (TestRulesResponseObject, error) {
	surface := ""
	if req.Body.Surface != nil {
		surface = string(*req.Body.Surface)
	}
	v, err := h.S.Rules.Test(ctx, surface, req.Body.Text)
	if err != nil {
		return nil, err
	}
	out := TestRules200JSONResponse{Action: RuleTestResultAction("allow"), Matches: make([]RuleMatch, len(v.Matches))}
	if a := v.Action(); a != "" {
		out.Action = RuleTestResultAction(a)
	}
	for i, m := range v.Matches {
		out.Matches[i] = RuleMatch{RuleId: m.RuleID, Rule: m.Rule, List: m.List, Action: RuleAction(m.Action), Evidence: m.Evidence}
	}
	return out, nil
}

func (h *Handlers) ListKeywordLists(ctx context.Context, _ ListKeywordListsRequestObject) (ListKeywordListsResponseObject, error) {
	ls, err := h.S.Rules.KeywordLists(ctx)
	if err != nil {
		return nil, err
	}
	out := ListKeywordLists200JSONResponse{Items: make([]KeywordList, len(ls))}
	for i, l := range ls {
		out.Items[i] = listOut(l)
	}
	return out, nil
}

func (h *Handlers) CreateKeywordList(ctx context.Context, req CreateKeywordListRequestObject) (CreateKeywordListResponseObject, error) {
	l, _, err := h.S.Rules.CreateKeywordList(ctx, req.Body.Code, req.Body.Name, req.Body.Terms)
	if err != nil {
		return nil, err
	}
	return CreateKeywordList201JSONResponse(listOut(l)), nil
}

func (h *Handlers) UpdateKeywordList(ctx context.Context, req UpdateKeywordListRequestObject) (UpdateKeywordListResponseObject, error) {
	l, err := h.S.Rules.UpdateKeywordList(ctx, uuid.UUID(req.ListId), req.Body.Name, req.Body.Terms)
	if err != nil {
		return nil, err
	}
	return UpdateKeywordList200JSONResponse(listOut(l)), nil
}

func (h *Handlers) ListBlockedDomains(ctx context.Context, req ListBlockedDomainsRequestObject) (ListBlockedDomainsResponseObject, error) {
	after, err := httpx.DecodeCursor(req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	q := ""
	if req.Params.Q != nil {
		q = *req.Params.Q
	}
	page, err := h.S.Rules.BlockedDomains(ctx, q, after, httpx.PageSize(req.Params.Limit))
	if err != nil {
		return nil, err
	}
	out := ListBlockedDomains200JSONResponse{Items: make([]BlockedDomain, len(page.Items)), NextCursor: page.NextCursor}
	for i, d := range page.Items {
		out.Items[i] = domainOut(d)
	}
	return out, nil
}

func (h *Handlers) BlockDomain(ctx context.Context, req BlockDomainRequestObject) (BlockDomainResponseObject, error) {
	d, err := h.S.Rules.BlockDomain(ctx, req.Domain, req.Body.Reason)
	if err != nil {
		return nil, err
	}
	return BlockDomain200JSONResponse(domainOut(d)), nil
}

func (h *Handlers) UnblockDomain(ctx context.Context, req UnblockDomainRequestObject) (UnblockDomainResponseObject, error) {
	if err := h.S.Rules.UnblockDomain(ctx, req.Domain); err != nil {
		return nil, err
	}
	return UnblockDomain204Response{}, nil
}
