package live

import (
	"context"
	"crypto/hmac"
	"crypto/sha1" // #nosec G505 -- matches the media server's signature scheme
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/live/store"
	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

type fakeAdmit struct {
	Service
	got Admission
}

func (f *fakeAdmit) Admit(_ context.Context, a Admission) (Verdict, error) {
	f.got = a
	return Verdict{Allowed: true, NewURL: "rtmp://ome:1935/app/x"}, nil
}

func sign(secret, body string) string {
	m := hmac.New(sha1.New, []byte(secret))
	m.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func TestAdmissionHandlerChecksTheSignature(t *testing.T) {
	f := &fakeAdmit{}
	h := AdmissionHandler(f, []byte("s3cret"))
	body := `{"request":{"direction":"incoming","protocol":"rtmp","status":"opening","url":"rtmp://ome:1935/app/lk_abc"}}`

	for _, sig := range []string{"", "AAAA", sign("other", body)} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.Header.Set(SignatureHeader, sig)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("signature %q: status %d", sig, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set(SignatureHeader, sign("s3cret", body)+"=") // padding tolerated
	h.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || out["allowed"] != true || out["new_url"] != "rtmp://ome:1935/app/x" || f.got.URL != "rtmp://ome:1935/app/lk_abc" {
		t.Fatalf("status %d, body %s, admitted %+v", rec.Code, rec.Body, f.got)
	}
}

func TestAdmissionHandlerWithoutSecretRefusesAll(t *testing.T) {
	rec := httptest.NewRecorder()
	body := `{"request":{}}`
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	req.Header.Set(SignatureHeader, sign("", body))
	AdmissionHandler(&fakeAdmit{}, nil).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestStreamName(t *testing.T) {
	if _, n, ok := streamName("rtmp://h:1935/app/lk_x?foo=1"); !ok || n != "lk_x" {
		t.Fatal(n, ok)
	}
	for _, bad := range []string{"rtmp://h/app", "rtmp://h/app/a/b", "::"} {
		if _, _, ok := streamName(bad); ok {
			t.Fatal(bad)
		}
	}
}

func TestPlaybackURLOnlyWhileLive(t *testing.T) {
	s := &service{cfg: Config{PlaybackURL: "https://live.example/", App: "app"}}
	id := uuid.New()
	_ = httpx.Cursor{}
	if got := s.out(storeStream(id, StatusLive), 3); got.HLSURL != "https://live.example/app/"+id.String()+"/llhls.m3u8" || got.Viewers != 3 {
		t.Fatalf("%+v", got)
	}
	if got := s.out(storeStream(id, StatusEnded), 3); got.HLSURL != "" || got.Viewers != 0 {
		t.Fatalf("%+v", got)
	}
}

func storeStream(id uuid.UUID, status string) store.LiveStream {
	return store.LiveStream{ID: id, Status: status}
}
