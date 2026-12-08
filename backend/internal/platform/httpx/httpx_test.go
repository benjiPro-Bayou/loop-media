package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestWriteProblemRendersProblemAndHidesInternalErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
		title  string
	}{
		{"problem", NotFound("nope"), 404, "Not found"},
		{"wrapped", errors.Join(Conflict("x")), 409, "Conflict"},
		{"internal", errors.New("pq: password=secret"), 500, "Internal Server Error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req = req.WithContext(WithRequestID(req.Context(), "req_test1234"))
			WriteProblem(rec, req, tc.err)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Fatalf("content type = %q", ct)
			}
			var p Problem
			if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
				t.Fatal(err)
			}
			if p.Title != tc.title || p.Status != tc.status || p.Instance != "req_test1234" || p.Type == "" {
				t.Fatalf("problem = %+v", p)
			}
			if strings.Contains(rec.Body.String(), "secret") {
				t.Fatal("internal error detail leaked")
			}
		})
	}
}

func TestRequestIDEchoesValidAndReplacesInvalid(t *testing.T) {
	var seen string
	h := RequestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen = RequestID(r.Context()) }))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(RequestIDHeader, "client-req-12345")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if seen != "client-req-12345" || rec.Header().Get(RequestIDHeader) != "client-req-12345" {
		t.Fatalf("valid id not echoed: ctx=%q header=%q", seen, rec.Header().Get(RequestIDHeader))
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(RequestIDHeader, "bad id\r\ninjected")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !strings.HasPrefix(seen, "req_") || rec.Header().Get(RequestIDHeader) != seen {
		t.Fatalf("invalid id not replaced: %q", seen)
	}
}

func TestJSONBodyMiddleware(t *testing.T) {
	ok := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	h := JSONBodyMiddleware(16)(ok)
	for _, tc := range []struct {
		ct, body string
		want     int
	}{
		{"application/json", `{}`, 204},
		{"application/json; charset=utf-8", `{}`, 204},
		{"application/json; charset=latin1", `{}`, 415},
		{"text/plain", `{}`, 415},
		{"", `{}`, 415},
		{"application/json", `{"a":"0123456789abcdef"}`, 413},
		{"", ``, 204}, // no body, no content type needed
	} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
		if tc.ct != "" {
			req.Header.Set("Content-Type", tc.ct)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("ct=%q body=%q: status %d, want %d", tc.ct, tc.body, rec.Code, tc.want)
		}
	}
}

func TestCursorRoundTripAndRejectsGarbage(t *testing.T) {
	c := Cursor{At: time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC), ID: uuid.New()}
	s := EncodeCursor(c)
	got, err := DecodeCursor(&s)
	if err != nil || !got.At.Equal(c.At) || got.ID != c.ID {
		t.Fatalf("round trip: %v %+v", err, got)
	}
	for _, bad := range []string{"!!!", "e30", "bm90IGpzb24"} {
		if _, err := DecodeCursor(&bad); err == nil {
			t.Errorf("cursor %q accepted", bad)
		}
	}
	if got, err := DecodeCursor(nil); got != nil || err != nil {
		t.Fatal("nil cursor should mean first page")
	}
}

func TestPageSizeAndBuildPage(t *testing.T) {
	big, neg := 500, -1
	if PageSize(nil) != DefaultPageSize || PageSize(&big) != MaxPageSize || PageSize(&neg) != DefaultPageSize {
		t.Fatal("page size clamp")
	}
	rows := []int{1, 2, 3}
	key := func(i int) Cursor { return Cursor{At: time.Unix(int64(i), 0), ID: uuid.New()} }
	if p := BuildPage(rows, 3, key); len(p.Items) != 3 || p.NextCursor != nil {
		t.Fatalf("exact page: %+v", p)
	}
	if p := BuildPage(rows, 2, key); len(p.Items) != 2 || p.NextCursor == nil {
		t.Fatalf("short page: %+v", p)
	}
}

func TestNormalizeJSON(t *testing.T) {
	cases := []struct{ in, want string }{
		{`{"size_bytes": 8028837.0}`, `{"size_bytes":8028837}`},
		{`{"a": [1e3, 2.5, -0.0]}`, `{"a":[1000,2.5,0]}`},
		{`{"a": 1, "b": "x<y"}`, `{"a": 1, "b": "x<y"}`}, // unchanged bytes
		{`{"big": 1e300}`, `{"big": 1e300}`},             // too large to rewrite
		{`not json`, `not json`},                         // left for the validator
	}
	for _, c := range cases {
		got, err := NormalizeJSON([]byte(c.in))
		if err != nil || string(got) != c.want {
			t.Errorf("NormalizeJSON(%s) = %s, %v; want %s", c.in, got, err, c.want)
		}
	}
	for _, in := range []string{`{"a": "x\u0000y"}`, `{"a\u0000": 1}`, `[["\u0000"]]`} {
		if _, err := NormalizeJSON([]byte(in)); err == nil {
			t.Errorf("NormalizeJSON(%s) accepted NUL", in)
		}
	}
}

func TestRowLimitIsPageSizePlusOneAndClamped(t *testing.T) {
	for _, c := range []struct {
		in   int
		want int32
	}{{1, 2}, {20, 21}, {MaxPageSize, MaxPageSize + 1}, {MaxPageSize + 5, MaxPageSize + 1}, {0, MaxPageSize + 1}, {-3, MaxPageSize + 1}} {
		if got := RowLimit(c.in); got != c.want {
			t.Errorf("RowLimit(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}
