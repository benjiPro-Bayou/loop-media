package integration

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
)

// A hash-list match from the media worker (ADR 0054): the video is
// rejected without detail, the creator suspended, and a case opened that
// a moderator closes with the hotline's report number.
func TestSafetyMatchOpensCase(t *testing.T) {
	creator := newUser(t)
	mod := moderatorUser(t)
	id, _ := uploadedVideo(t, &creator)
	match := events.MediaRejected{VideoID: id, Reason: events.RejectBlocked,
		Match: &events.SafetyMatch{Source: "ncmec", Kind: "pdq", Distance: 9, FrameMS: 3000}}
	mediaResult(t, events.SubjectMediaRejected, id, match)
	mediaResult(t, events.SubjectMediaRejected, id, match) // a redelivery opens no second case

	var found api.SafetyCase
	eventually(t, "safety case opened", func() bool {
		r := do(t, req{method: "GET", path: "/v1/moderation/safety-cases", as: &mod})
		expect(t, r, 200)
		var page api.SafetyCasePage
		r.json(t, &page)
		for _, c := range page.Items {
			if c.VideoId == id {
				found = c
				return true
			}
		}
		return false
	})
	if found.CreatorId != creator.ID || found.Source != "ncmec" || found.Distance != 9 || found.Status != api.SafetyCaseStatusOpen {
		t.Fatalf("case = %+v", found)
	}
	var state, reason string
	if err := pool.QueryRow(context.Background(), `SELECT state::text, coalesce(reject_reason, '') FROM content.videos WHERE id = $1`, id).Scan(&state, &reason); err != nil || state != "rejected" || reason != "blocked" {
		t.Fatalf("video %s %s, %v", state, reason, err)
	}
	var status string
	if err := pool.QueryRow(context.Background(), `SELECT status FROM moderation.account_standing WHERE user_id = $1`, creator.ID).Scan(&status); err != nil || status != "suspended" {
		t.Fatalf("standing = %q, %v", status, err)
	}
	var cases int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM moderation.safety_cases WHERE video_id = $1`, id).Scan(&cases)
	if cases != 1 {
		t.Fatalf("%d cases", cases)
	}

	// Ordinary users never see the queue; a report needs the hotline and number.
	expect(t, do(t, req{method: "GET", path: "/v1/moderation/safety-cases", as: &creator}), 403)
	path := "/v1/moderation/safety-cases/" + found.Id.String() + "/decision"
	expect(t, do(t, req{method: "POST", path: path, as: &mod, idem: uuid.NewString(), body: map[string]any{"status": "reported", "hotline": "NCMEC"}}), 400)
	r := do(t, req{method: "POST", path: path, as: &mod, idem: uuid.NewString(), body: map[string]any{"status": "reported", "hotline": "NCMEC CyberTipline", "reference": "198765432"}})
	expect(t, r, 200)
	var c api.SafetyCase
	r.json(t, &c)
	if c.Status != api.SafetyCaseStatusReported || c.Reference != "198765432" || c.DecidedBy == nil || *c.DecidedBy != mod.ID {
		t.Fatalf("decided = %+v", c)
	}
	expect(t, do(t, req{method: "POST", path: path, as: &mod, idem: uuid.NewString(), body: map[string]any{"status": "dismissed", "note": "x"}}), 409)
	if n := auditCount(t, "safety_case.reported", id); n != 1 {
		t.Fatalf("audit entries %d", n)
	}
}
