package safety

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"
	"time"
)

// Visual classification (ADR 0057). Sampled frames of each upload go to an
// on-prem image classifier; the highest score per label across frames
// decides whether the video is published, published and queued for
// review, or held until a moderator looks.

// Labels the policy acts on. A classifier may return others; they are
// kept but do not hold a video.
const (
	LabelNudity   = "nudity"
	LabelSexual   = "sexual"
	LabelViolence = "violence"
	LabelGore     = "gore"
)

// Policy thresholds on a 0..1 score.
const (
	HoldScore   = 0.85 // held for review, not published
	ReviewScore = 0.60 // published, with a report in the queue
	// MaxClassifyFrames caps the frames sent per upload.
	MaxClassifyFrames = 12
)

// ActionLabels are the labels HoldScore and ReviewScore apply to.
var ActionLabels = []string{LabelNudity, LabelSexual, LabelViolence, LabelGore}

// Classifier scores images.
type Classifier interface {
	// Classify returns, for each label, the highest score over frames.
	Classify(ctx context.Context, frames []image.Image) (map[string]float64, error)
}

// HTTPClassifier calls a classifier service:
//
//	POST <URL>  {"images": ["<base64 JPEG>", ...]}
//	200         {"results": [{"<label>": <score 0..1>, ...}, ...]}
//
// one result per image, in order. Any model can sit behind it (OQ-AM1).
type HTTPClassifier struct {
	URL    string
	Client *http.Client
}

func (c HTTPClassifier) Classify(ctx context.Context, frames []image.Image) (map[string]float64, error) {
	if len(frames) == 0 {
		return map[string]float64{}, nil
	}
	req := struct {
		Images []string `json:"images"`
	}{}
	for _, f := range frames {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, f, &jpeg.Options{Quality: 80}); err != nil {
			return nil, err
		}
		req.Images = append(req.Images, base64.StdEncoding.EncodeToString(buf.Bytes()))
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	hr.Header.Set("Content-Type", "application/json")
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	resp, err := client.Do(hr) // #nosec G704 -- URL is the operator-configured in-cluster classifier
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("classifier: HTTP %d", resp.StatusCode)
	}
	var out struct {
		Results []map[string]float64 `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("classifier: %w", err)
	}
	if len(out.Results) != len(frames) {
		return nil, fmt.Errorf("classifier: %d results for %d images", len(out.Results), len(frames))
	}
	return MaxScores(out.Results), nil
}

// MaxScores is the highest score per label, clamped to 0..1.
func MaxScores(results []map[string]float64) map[string]float64 {
	top := map[string]float64{}
	for _, r := range results {
		for l, s := range r {
			s = min(max(s, 0), 1)
			if s > top[l] {
				top[l] = s
			}
		}
	}
	return top
}

// Verdict is what the policy does with scores: "hold", "review" or "".
// label is the highest-scoring action label.
func Verdict(scores map[string]float64) (action, label string, score float64) {
	for _, l := range ActionLabels {
		if s := scores[l]; s > score {
			label, score = l, s
		}
	}
	switch {
	case score >= HoldScore:
		return "hold", label, score
	case score >= ReviewScore:
		return "review", label, score
	}
	return "", label, score
}

// RGBImage wraps packed 8-bit RGB as an image.
func RGBImage(rgb []byte, w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i, j := 0, 0; i+2 < len(rgb) && j+3 < len(img.Pix); i, j = i+3, j+4 {
		img.Pix[j], img.Pix[j+1], img.Pix[j+2], img.Pix[j+3] = rgb[i], rgb[i+1], rgb[i+2], 255
	}
	return img
}
