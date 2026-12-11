package integration

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/moderation"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// TestStrikePolicy covers the OQ-U2 default (ADR 0022): removals for the
// gravest reasons give a strike unless the moderator says no, three strikes
// in 90 days suspend for 7 days on their own, and a restore voids the
// removal's strike.
func TestStrikePolicy(t *testing.T) {
	mod := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	creator := signedUp(t)
	detail := func() api.AdminUserDetail {
		return liveCall[api.AdminUserDetail](t, req{method: "GET", path: "/v1/admin/users/" + creator.ID.String(), as: &mod}, 200)
	}
	// Videos are made up front: a suspended or banned creator cannot upload.
	videos := make([]uuid.UUID, 6)
	for i := range videos {
		videos[i] = publishedVideo(t, &creator)
	}
	// Restore needs a finished video.
	if _, err := pool.Exec(context.Background(), `UPDATE content.videos SET media_prefix = 'videos/x' WHERE id = $1`, videos[1]); err != nil {
		t.Fatal(err)
	}
	next := 0
	remove := func(body map[string]any) string {
		t.Helper()
		v := videos[next]
		next++
		expect(t, do(t, req{method: "PUT", path: "/v1/admin/videos/" + v.String() + "/removal", as: &mod, body: body}), 200)
		return v.String()
	}

	// A reason outside the strike list gives none by default; strike: true does.
	remove(map[string]any{"reason": "Spam or scams"})
	if d := detail(); d.Strikes != 0 {
		t.Fatalf("strikes after spam removal = %d", d.Strikes)
	}
	first := remove(map[string]any{"reason": "Spam or scams", "strike": true})
	// A strike reason gives one by default; strike: false holds it back.
	remove(map[string]any{"reason": "Hate speech", "strike": false})
	if d := detail(); d.Strikes != 1 || d.Standing != nil {
		t.Fatalf("after 2 strikes-worth = %+v", d)
	}
	remove(map[string]any{"reason": "Hate speech"})
	if d := detail(); d.Strikes != 2 || d.Standing != nil {
		t.Fatalf("after 2 strikes = %+v", d)
	}

	// Restoring a removed video voids its strike.
	expect(t, do(t, req{method: "POST", path: "/v1/admin/videos/" + first + "/restoration", as: &mod, body: map[string]any{"reason": "Mistake"}}), 200)
	d := detail()
	if d.Strikes != 1 {
		t.Fatalf("strikes after restore = %d", d.Strikes)
	}
	voided := 0
	for _, a := range d.Actions {
		if a.Action == "strike" && a.VoidedAt != nil {
			voided++
		}
	}
	if voided != 1 {
		t.Fatalf("voided strikes = %d, actions %+v", voided, d.Actions)
	}

	// Two more strikes (one given by hand) make three: automatic 7-day suspension.
	remove(map[string]any{"reason": "Minor safety"})
	if d := detail(); d.Strikes != 2 || d.Standing != nil {
		t.Fatalf("after 2 live strikes = %+v", d)
	}
	expect(t, act(t, &mod, creator.ID, map[string]any{"action": "strike", "reason": "Harassment or bullying"}), 200)
	d = detail()
	if d.Strikes != 3 || d.Standing == nil || d.Standing.Status != "suspended" || d.Standing.Reason != moderation.AutoSuspendReason || d.Standing.Until == nil {
		t.Fatalf("after 3 strikes = %+v", d)
	}
	if days := time.Until(*d.Standing.Until).Hours() / 24; days < 6.9 || days > 7.1 {
		t.Fatalf("suspended for %.2f days", days)
	}
	expect(t, do(t, req{method: "GET", path: "/v1/feed", as: &creator}), 403)

	// A longer suspension or a ban is never shortened by a later strike.
	expect(t, act(t, &mod, creator.ID, map[string]any{"action": "ban", "reason": "Repeat violations"}), 200)
	remove(map[string]any{"reason": "Violence or dangerous acts"})
	if d := detail(); d.Strikes != 4 || d.Standing == nil || d.Standing.Status != "banned" {
		t.Fatalf("after ban + strike = %+v", d)
	}
}
