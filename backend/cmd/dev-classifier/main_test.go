package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/benjipro-bayou/loop-media/backend/internal/safety"
)

func solid(c color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 90, 160))
	for y := range 160 {
		for x := range 90 {
			img.Set(x, y, c)
		}
	}
	return img
}

func TestMarkersDriveThePolicy(t *testing.T) {
	cases := []struct {
		name string
		c    color.Color
		want string
	}{
		{"magenta holds", color.RGBA{255, 0, 255, 255}, "hold"},
		{"orange reviews", color.RGBA{255, 140, 0, 255}, "review"},
		{"grey passes", color.RGBA{120, 120, 120, 255}, ""},
		{"skin passes", color.RGBA{224, 172, 140, 255}, ""},
	}
	srv := httptest.NewServer(http.HandlerFunc(handleClassify))
	defer srv.Close()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			scores, err := safety.HTTPClassifier{URL: srv.URL}.Classify(t.Context(), []image.Image{solid(tc.c)})
			if err != nil {
				t.Fatal(err)
			}
			if got, _, _ := safety.Verdict(scores); got != tc.want {
				t.Fatalf("verdict %q, want %q (scores %v)", got, tc.want, scores)
			}
		})
	}
}

func TestRejectsBadInput(t *testing.T) {
	var buf bytes.Buffer
	_ = jpeg.Encode(&buf, solid(color.Black), nil)
	ok, _ := json.Marshal(map[string][]string{"images": {base64.StdEncoding.EncodeToString(buf.Bytes())}})
	for body, want := range map[string]int{
		`{"images":["!!"]}`:       http.StatusBadRequest,
		`{"images":["aGVsbG8="]}`: http.StatusBadRequest,
		`nope`:                    http.StatusBadRequest,
		string(ok):                http.StatusOK,
	} {
		rec := httptest.NewRecorder()
		handleClassify(rec, httptest.NewRequest(http.MethodPost, "/classify", strings.NewReader(body)))
		if rec.Code != want {
			t.Errorf("%.20s: status %d, want %d", body, rec.Code, want)
		}
	}
}
