package integration

import (
	"bytes"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/cmd/core-api/api"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/authz"
)

// The profile photo and changing the username (ADR 0064).

func TestProfilePhoto(t *testing.T) {
	u, other := signedUp(t), signedUp(t)
	jpg := map[string]string{"Content-Type": "image/png"}
	put := func(as *user) string {
		got := call[api.User](t, req{method: "PUT", path: "/v1/users/me/photo", as: as, raw: pngPhoto(t), headers: jpg}, 200)
		if got.PhotoUrl == nil || !strings.HasPrefix(*got.PhotoUrl, mediaBase+"/profiles/"+as.ID.String()+"/") {
			t.Fatalf("photo_url = %v", got.PhotoUrl)
		}
		return strings.TrimPrefix(*got.PhotoUrl, mediaBase+"/")
	}
	first := put(&u)
	if img, format, err := image.Decode(bytes.NewReader(shopImages.get(first))); err != nil || format != "jpeg" || img.Bounds().Dx() != 24 || img.Bounds().Dy() != 24 {
		t.Fatalf("stored photo: %s %v, %v; want a 24 x 24 JPEG", format, img, err)
	}
	// Others see it; a new one replaces the file.
	if p := profile(t, &other, u.ID); p.PhotoUrl == nil || !strings.HasSuffix(*p.PhotoUrl, first) {
		t.Fatalf("profile photo = %v", p.PhotoUrl)
	}
	second := put(&u)
	if second == first || shopImages.get(first) != nil || shopImages.get(second) == nil {
		t.Fatal("old photo kept, or new one missing")
	}
	expect(t, do(t, req{method: "PUT", path: "/v1/users/me/photo", as: &u, raw: "not a photo", headers: jpg}), 400)
	expect(t, do(t, req{method: "DELETE", path: "/v1/users/me/photo", as: &u}), 204)
	expect(t, do(t, req{method: "DELETE", path: "/v1/users/me/photo", as: &u}), 204)
	if p := profile(t, &other, u.ID); p.PhotoUrl != nil || shopImages.get(second) != nil {
		t.Fatal("photo still there after removal")
	}

	// A moderator can take one down, with a reason, audited.
	key := put(&u)
	mod := newUser(t, withRoles(authz.RoleModerator), withMFA(time.Minute))
	down := "/v1/admin/users/" + u.ID.String() + "/photo-removal"
	expect(t, do(t, req{method: "POST", path: down, as: &other, body: map[string]any{"reason": "Nudity"}}), 403)
	expect(t, do(t, req{method: "POST", path: down, as: &mod, body: map[string]any{"reason": "Nudity"}}), 204)
	if shopImages.get(key) != nil {
		t.Fatal("photo still stored after a moderator removed it")
	}
	var n int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM audit.events WHERE action = 'account.photo_removed' AND subject_id = $1`, u.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows = %d, %v", n, err)
	}
}

func TestChangeUsername(t *testing.T) {
	a, b := signedUp(t), signedUp(t)
	old := call[api.User](t, req{method: "GET", path: "/v1/users/me", as: &a}, 200).Handle
	name := "n." + strings.ReplaceAll(uuid.NewString(), "-", "")[:10]
	patch := func(as *user, handle string) req {
		return req{method: "PATCH", path: "/v1/users/me", as: as, body: map[string]any{"handle": handle}}
	}
	if got := call[api.User](t, patch(&a, strings.ToUpper(name)), 200); got.Handle != name {
		t.Fatalf("handle = %q, want %q", got.Handle, name)
	}
	if n := outboxCount(t, "user.created", "handle", name); n != 1 {
		t.Fatalf("search heard about the new username %d times, want 1", n)
	}
	// The same name again is fine; another change has to wait.
	call[api.User](t, patch(&a, name), 200)
	expect(t, do(t, patch(&a, name+"x")), 422)
	// Taken, just given up, reserved, or malformed.
	expect(t, do(t, patch(&b, name)), 409)
	expect(t, do(t, patch(&b, old)), 409)
	expect(t, do(t, patch(&b, "support")), 409)
	for _, bad := range []string{"ab", ".abc", "abc.", "a b c", "ሰላም"} {
		expect(t, do(t, patch(&b, bad)), 400)
	}
}
