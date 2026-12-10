package integration

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation/rules"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// Rules are global, so each test uses its own random terms and domains
// and turns its rules off when it ends.

func createRule(t *testing.T, mod *user, body map[string]any) api.Rule {
	t.Helper()
	r := do(t, req{method: "POST", path: "/v1/moderation/rules", as: mod, idem: uuid.NewString(), body: body})
	expect(t, r, 201)
	var out api.Rule
	r.json(t, &out)
	t.Cleanup(func() {
		body["enabled"] = false
		do(t, req{method: "PUT", path: "/v1/moderation/rules/" + out.Id.String(), as: mod, body: body})
	})
	return out
}

func TestRulesScreenCommentsCaptionsAndMessages(t *testing.T) {
	mod := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	creator, fan := signedUp(t), signedUp(t)
	video := publishedVideo(t, &creator)
	word := "zq" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	code := "KW-T" + strings.ToUpper(word[2:8])

	// A keyword list with a wildcard term.
	r := do(t, req{method: "POST", path: "/v1/moderation/keyword-lists", as: &mod, idem: uuid.NewString(),
		body: map[string]any{"code": code, "name": "Test scam", "terms": []string{"send * get " + word, "SEND * GET " + word, ""}}})
	expect(t, r, 201)
	var list api.KeywordList
	r.json(t, &list)
	if len(list.Terms) != 1 || list.Terms[0] != "send * get "+word {
		t.Fatalf("terms = %q", list.Terms)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/keyword-lists", as: &mod, idem: uuid.NewString(),
		body: map[string]any{"code": code, "name": "Again", "terms": []string{}}}), 409)

	// Keyword rules need a list; link rules take none.
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/rules", as: &mod, idem: uuid.NewString(),
		body: map[string]any{"name": "x", "enabled": true, "kind": "keyword", "surfaces": []string{"comment"}, "action": "block"}}), 422)
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/rules", as: &mod, idem: uuid.NewString(),
		body: map[string]any{"name": "x", "enabled": true, "kind": "link", "list_id": list.Id, "surfaces": []string{"comment"}, "action": "block"}}), 422)

	review := createRule(t, &mod, map[string]any{"name": "Scam review", "enabled": true, "kind": "keyword", "list_id": list.Id,
		"surfaces": []string{"comment", "caption", "message"}, "action": "review"})
	if !strings.HasPrefix(review.Code, "RL-") || review.ListCode != code {
		t.Fatalf("rule = %+v", review)
	}

	// Review: the comment is posted and a filter report is filed.
	text := "Send $50 and   GET " + word + " back"
	r = do(t, req{method: "POST", path: "/v1/videos/" + video.String() + "/comments", as: &fan, idem: uuid.NewString(), body: map[string]any{"body": text}})
	expect(t, r, 201)
	var c api.Comment
	r.json(t, &c)
	var reports int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM moderation.reports WHERE reporter_id = $1 AND target_type = 'comment' AND target_id = $2 AND status = 'open'`,
		rules.SystemReporter, c.Id).Scan(&reports); err != nil || reports != 1 {
		t.Fatalf("filter reports = %d, %v", reports, err)
	}

	// Test a rule shows the match without saving.
	r = do(t, req{method: "POST", path: "/v1/moderation/rule-tests", as: &mod, body: map[string]any{"text": text}})
	expect(t, r, 200)
	var res api.RuleTestResult
	r.json(t, &res)
	if res.Action != "review" || len(res.Matches) != 1 || res.Matches[0].Rule != review.Code || res.Matches[0].List != code {
		t.Fatalf("test = %+v", res)
	}

	// Block: a link to a blocked domain (or a subdomain) is refused.
	domain := word + ".example"
	expect(t, do(t, req{method: "PUT", path: "/v1/moderation/blocked-domains/" + strings.ToUpper(domain), as: &mod, body: map[string]any{"reason": "Phishing"}}), 200)
	block := createRule(t, &mod, map[string]any{"name": "Blocked links", "enabled": true, "kind": "link", "surfaces": []string{"comment", "message", "caption"}, "action": "block"})
	r = do(t, req{method: "POST", path: "/v1/videos/" + video.String() + "/comments", as: &fan, idem: uuid.NewString(),
		body: map[string]any{"body": "free coins at https://www.login." + domain + "/x"}})
	expect(t, r, 422)
	r = do(t, req{method: "POST", path: "/v1/videos/uploads", as: &creator, idem: uuid.NewString(),
		body: map[string]any{"content_type": "video/mp4", "size_bytes": 1000, "caption": "visit " + domain}})
	expect(t, r, 422)

	// Direct messages are screened too.
	r = openConversation(t, &fan, creator.ID)
	expect(t, r, 200)
	var conv api.Conversation
	r.json(t, &conv)
	expect(t, do(t, req{method: "POST", path: "/v1/conversations/" + conv.Id.String() + "/messages", as: &fan, idem: uuid.NewString(), body: map[string]any{"body": domain}}), 422)
	expect(t, do(t, req{method: "POST", path: "/v1/conversations/" + conv.Id.String() + "/messages", as: &fan, idem: uuid.NewString(), body: map[string]any{"body": "hello there"}}), 201)

	// The rules list counts hits; a no-violation decision feeds the FP rate.
	var reportID uuid.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM moderation.reports WHERE reporter_id = $1 AND target_id = $2`, rules.SystemReporter, c.Id).Scan(&reportID); err != nil {
		t.Fatal(err)
	}
	expect(t, do(t, req{method: "POST", path: "/v1/moderation/reports/" + reportID.String() + "/decision", as: &mod, idem: uuid.NewString(),
		body: map[string]any{"status": "no_violation", "note": "joke"}}), 200)
	ov := liveCall[api.RuleOverview](t, req{method: "GET", path: "/v1/moderation/rules", as: &mod}, 200)
	seen := map[string]api.Rule{}
	for _, x := range ov.Items {
		seen[x.Code] = x
	}
	if got := seen[review.Code]; got.Hits24h != 1 || got.Reviewed30d != 1 || got.FpRate == nil || *got.FpRate != 1 {
		t.Fatalf("review rule = %+v", got)
	}
	if got := seen[block.Code]; got.Hits24h != 3 || got.FpRate != nil {
		t.Fatalf("block rule = %+v", got)
	}
	if ov.KeywordLists < 1 || ov.BlockedDomains < 1 {
		t.Fatalf("overview counts = %+v", ov)
	}

	// Turning a rule off stops it at once (TTL 0 in tests).
	expect(t, do(t, req{method: "PUT", path: "/v1/moderation/rules/" + block.Id.String(), as: &mod,
		body: map[string]any{"name": "Blocked links", "enabled": false, "kind": "link", "surfaces": []string{"comment"}, "action": "block"}}), 200)
	expect(t, do(t, req{method: "POST", path: "/v1/videos/" + video.String() + "/comments", as: &fan, idem: uuid.NewString(),
		body: map[string]any{"body": "see " + domain}}), 201)

	// Domains page, search and unblock (twice is harmless); all audited.
	page := liveCall[api.BlockedDomainPage](t, req{method: "GET", path: "/v1/moderation/blocked-domains?q=" + word, as: &mod}, 200)
	if len(page.Items) != 1 || page.Items[0].Domain != domain {
		t.Fatalf("domains = %+v", page)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/moderation/blocked-domains?q=%25", as: &mod}), 400)
	expect(t, do(t, req{method: "DELETE", path: "/v1/moderation/blocked-domains/" + domain, as: &mod}), 204)
	expect(t, do(t, req{method: "DELETE", path: "/v1/moderation/blocked-domains/" + domain, as: &mod}), 204)
	if rows := auditFor(t, "rule", review.Id); len(rows) < 1 {
		t.Fatalf("audit rows = %d", len(rows))
	}
	if rows := auditFor(t, "keyword_list", list.Id); len(rows) != 1 {
		t.Fatalf("list audit rows = %d", len(rows))
	}
}
