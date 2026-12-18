package safety

import (
	"context"
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPClassifier(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Images []string `json:"images"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Images) != 2 || in.Images[0] == "" {
			http.Error(w, "bad", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]float64{{"nudity": 0.2, "violence": 0.7}, {"nudity": 0.9, "violence": 1.4}}})
	}))
	defer srv.Close()
	img := RGBImage(make([]byte, 8*8*3), 8, 8)
	got, err := HTTPClassifier{URL: srv.URL}.Classify(context.Background(), []image.Image{img, img})
	if err != nil || got["nudity"] != 0.9 || got["violence"] != 1 {
		t.Fatalf("scores %v, %v", got, err)
	}
	if _, err := (HTTPClassifier{URL: srv.URL}).Classify(context.Background(), []image.Image{img}); err == nil {
		t.Fatal("HTTP 400 not an error")
	}
}

func TestVerdict(t *testing.T) {
	for _, c := range []struct {
		scores        map[string]float64
		action, label string
	}{
		{map[string]float64{"nudity": 0.9}, "hold", "nudity"},
		{map[string]float64{"gore": 0.7, "nudity": 0.1}, "review", "gore"},
		{map[string]float64{"violence": 0.3}, "", "violence"},
		{map[string]float64{"weapon": 0.99}, "", ""},
		{nil, "", ""},
	} {
		if a, l, _ := Verdict(c.scores); a != c.action || l != c.label {
			t.Errorf("Verdict(%v) = %q %q, want %q %q", c.scores, a, l, c.action, c.label)
		}
	}
}
