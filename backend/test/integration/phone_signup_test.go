package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/identity"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

var (
	fakeSMS     = &identity.FakeSMS{}
	phoneSignup *identity.PhoneSignup
)

// CreatePhoneUser makes fakeDirectory a PhoneAccounts (ADR 0052).
func (f *fakeDirectory) CreatePhoneUser(_ context.Context, phone, _, _, _ string) (uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.Username == phone {
			return uuid.Nil, httpx.Conflict("this number already has a Loop account; sign in instead")
		}
	}
	id := uuid.New()
	f.users[id] = identity.StaffUser{ID: id, Username: phone, Enabled: true, CreatedAt: time.Now()}
	return id, nil
}

func postPublic(t *testing.T, path string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	r, err := http.NewRequest("POST", server.URL+path, bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

var codeRE = regexp.MustCompile(`\b(\d{6})\b`)

func smsCode(t *testing.T, phone string) string {
	t.Helper()
	m := codeRE.FindStringSubmatch(fakeSMS.Last(phone))
	if m == nil {
		t.Fatalf("no code sent to %s", phone)
	}
	return m[1]
}

func testPhone() string { return fmt.Sprintf("+2519%08d", time.Now().UnixNano()%100_000_000) }

func TestPhoneSignup(t *testing.T) {
	phone := testPhone()
	if st, _ := postPublic(t, identity.PhoneStartPath, map[string]any{"phone": phone}); st != 202 {
		t.Fatalf("start = %d", st)
	}
	code := smsCode(t, phone)
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	account := map[string]any{"phone": phone, "code": wrong, "password": "correct horse", "first_name": "Abebe", "last_name": "Bikila"}
	if st, p := postPublic(t, identity.PhoneVerifyPath, account); st != 422 || !strings.HasSuffix(fmt.Sprint(p["type"]), "phone-code-wrong") {
		t.Fatalf("wrong code = %d %v", st, p)
	}
	account["code"] = code
	st, out := postPublic(t, identity.PhoneVerifyPath, account)
	if st != 201 || out["username"] != phone {
		t.Fatalf("verify = %d %v", st, out)
	}
	// The code is used up; a second sign-up for the number is refused.
	if st, _ := postPublic(t, identity.PhoneVerifyPath, account); st != 422 {
		t.Fatalf("reused code = %d", st)
	}
	time.Sleep(10 * time.Millisecond)
	// A new code can be requested only after the resend wait.
	other := testPhone()
	postPublic(t, identity.PhoneStartPath, map[string]any{"phone": other})
	if st, _ := postPublic(t, identity.PhoneStartPath, map[string]any{"phone": other}); st != 429 {
		t.Fatalf("resend too soon = %d", st)
	}
}

func TestPhoneSignupRefusals(t *testing.T) {
	for _, phone := range []string{"0911234567", "+15551234567", "+2519", "+251911234567x"} {
		if st, _ := postPublic(t, identity.PhoneStartPath, map[string]any{"phone": phone}); st != 400 {
			t.Fatalf("start %q = %d", phone, st)
		}
	}
	// Five wrong guesses lock the code.
	phone := testPhone()
	postPublic(t, identity.PhoneStartPath, map[string]any{"phone": phone})
	code := smsCode(t, phone)
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	acc := map[string]any{"phone": phone, "password": "correct horse", "first_name": "A", "last_name": "B"}
	for range identity.PhoneMaxAttempts {
		acc["code"] = wrong
		postPublic(t, identity.PhoneVerifyPath, acc)
	}
	acc["code"] = code
	if st, _ := postPublic(t, identity.PhoneVerifyPath, acc); st != 422 {
		t.Fatalf("after lockout = %d", st)
	}
	// Short passwords and missing names are refused before the code is checked.
	if st, _ := postPublic(t, identity.PhoneVerifyPath, map[string]any{"phone": phone, "code": code, "password": "short"}); st != 400 {
		t.Fatalf("short password = %d", st)
	}
}
