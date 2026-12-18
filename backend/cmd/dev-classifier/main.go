// Command dev-classifier is a development stand-in for the visual
// classifier (ADR 0057). It speaks the contract of safety.HTTPClassifier
// but runs no model: it scores frames by marker colours, so testers can
// make the policy act on purpose and real-looking videos pass.
//
//   - a frame mostly magenta (#FF00FF) scores nudity 0.95: the video is held
//   - a frame mostly orange (#FF8C00) scores violence 0.70: published and
//     queued for review
//   - anything else scores 0.01 on every label: published
//
// It is built only into the loop/dev-classifier image and is never part of
// a deployment.
//
//	dev-classifier   # listens on :4006, POST /classify
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg" // frames arrive as JPEG
	_ "image/png"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"
)

const (
	maxBody   = 32 << 20
	maxImages = 64
	// markerShare is the share of sampled pixels that must be the marker
	// colour.
	markerShare = 0.5
)

// Scores for each marker. Keep in step with safety.HoldScore and
// safety.ReviewScore so the markers land on either side of them.
var (
	baseline = map[string]float64{"nudity": 0.01, "sexual": 0.01, "violence": 0.01, "gore": 0.01}
	held     = map[string]float64{"nudity": 0.95, "sexual": 0.40, "violence": 0.01, "gore": 0.01}
	review   = map[string]float64{"nudity": 0.01, "sexual": 0.01, "violence": 0.70, "gore": 0.05}
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("POST /classify", handleClassify)
	addr := ":4006"
	if a := os.Getenv("LOOP_DEV_CLASSIFIER_ADDR"); a != "" {
		addr = a
	}
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: time.Minute}
	slog.Warn("dev-classifier: marker colours only, no model; development use only", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("dev-classifier stopped", "err", err)
		os.Exit(1)
	}
}

func handleClassify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Images []string `json:"images"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBody)).Decode(&in); err != nil {
		http.Error(w, "bad JSON", http.StatusBadRequest)
		return
	}
	if len(in.Images) > maxImages {
		http.Error(w, "too many images", http.StatusRequestEntityTooLarge)
		return
	}
	out := struct {
		Results []map[string]float64 `json:"results"`
	}{Results: make([]map[string]float64, 0, len(in.Images))}
	for _, b64 := range in.Images {
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			http.Error(w, "bad base64", http.StatusBadRequest)
			return
		}
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			http.Error(w, "bad image", http.StatusBadRequest)
			return
		}
		out.Results = append(out.Results, score(img))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

// score samples a grid of pixels and returns the scores for the marker
// colour most of them have, if any.
func score(img image.Image) map[string]float64 {
	b := img.Bounds()
	if b.Empty() {
		return baseline
	}
	const grid = 32
	var magenta, orange, n int
	for gy := range grid {
		for gx := range grid {
			x := b.Min.X + (2*gx+1)*b.Dx()/(2*grid)
			y := b.Min.Y + (2*gy+1)*b.Dy()/(2*grid)
			r16, g16, b16, _ := img.At(x, y).RGBA()
			r, g, bl := r16>>8, g16>>8, b16>>8
			n++
			switch {
			case r > 200 && g < 70 && bl > 200:
				magenta++
			case r > 200 && g > 100 && g < 180 && bl < 70:
				orange++
			}
		}
	}
	switch {
	case float64(magenta) >= markerShare*float64(n):
		return held
	case float64(orange) >= markerShare*float64(n):
		return review
	}
	return baseline
}
