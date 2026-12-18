package media

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The phone app ships the same catalogue; both must stay byte-identical.
func TestLooksCatalogueMatchesMobile(t *testing.T) {
	mobile, err := os.ReadFile("../../../frontend/apps/mobile-client/src/lib/looks.json")
	if err != nil {
		t.Skipf("mobile catalogue not found: %v", err)
	}
	if !bytes.Equal(mobile, looksJSON) {
		t.Fatal("backend/internal/media/looks.json differs from frontend/apps/mobile-client/src/lib/looks.json; copy one over the other")
	}
}

func TestLookClean(t *testing.T) {
	two := 2.0
	l := Look{Filter: "nope';rm", Strength: &two, Smooth: -1, Brighten: math.NaN(), Slim: -3, Effect: "x[y]"}.Clean()
	if l.Filter != "" || l.Effect != "" || l.Smooth != 0 || l.Brighten != 0 || l.Slim != 0 {
		t.Fatalf("unknown values kept: %+v", l)
	}
	if !l.Neutral() {
		t.Fatal("cleaned junk look should be neutral")
	}
	l = Look{Filter: "noir", Strength: &two}.Clean()
	if *l.Strength != 1 {
		t.Fatalf("strength not clamped: %v", *l.Strength)
	}
	if (Look{Slim: 0.3}).Neutral() || (Look{Slim: 7}).Clean().Slim != 1 {
		t.Fatal("slim must count and clamp")
	}
	zero := 0.0
	if !(Look{Filter: "noir", Strength: &zero}).Neutral() {
		t.Fatal("a filter at strength 0 is neutral")
	}
}

func TestLookColour(t *testing.T) {
	apply := func(a Affine, c [3]float64) [3]float64 {
		var o [3]float64
		for i := 0; i < 3; i++ {
			o[i] = a.O[i] + a.M[i][0]*c[0] + a.M[i][1]*c[1] + a.M[i][2]*c[2]
		}
		return o
	}
	mono := Look{Filter: "mono"}.Colour()
	got := apply(mono, [3]float64{1, 0, 0})
	if math.Abs(got[0]-0.2126) > 1e-9 || math.Abs(got[1]-0.2126) > 1e-9 {
		t.Fatalf("mono of red = %v, want luma 0.2126", got)
	}
	half := 0.5
	h := apply(Look{Filter: "mono", Strength: &half}.Colour(), [3]float64{1, 0, 0})
	if math.Abs(h[0]-(1+0.2126)/2) > 1e-9 {
		t.Fatalf("half-strength mono = %v", h)
	}
	b := apply(Look{Brighten: 1}.Colour(), [3]float64{0, 0.5, 1})
	if math.Abs(b[0]-0.15) > 1e-9 || math.Abs(b[2]-1) > 1e-9 {
		t.Fatalf("brighten = %v", b)
	}
	if !(Look{}).Colour().isIdentity() {
		t.Fatal("empty look must be identity")
	}
}

func TestLookFilterGraph(t *testing.T) {
	g, cube := Look{}.filterGraph(720, 1280, "/w/look.cube")
	if g != "" || cube {
		t.Fatalf("neutral graph = %q", g)
	}
	g, cube = Look{Filter: "vivid", Smooth: 0.5, Effect: "vignette"}.filterGraph(720, 1280, "/w/look.cube")
	want := "bilateral=sigmaS=7.11:sigmaR=0.090,lut3d=file='/w/look.cube':interp=trilinear,vignette=angle=PI/5"
	if g != want || !cube {
		t.Fatalf("graph = %q, want %q", g, want)
	}
	for _, e := range []string{"mirror", "pixelate", "chroma", "grain", "glow"} {
		g, _ := Look{Effect: e}.filterGraph(1080, 1920, "/w/look.cube")
		if g == "" {
			t.Fatalf("effect %s gave an empty graph", e)
		}
	}
}

// TestFFmpegBake runs every filter and effect through the real binary.
func TestFFmpegBake(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ffmpeg is required in CI")
		}
		t.Skip("ffmpeg not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	f := FFmpeg{}
	p, err := f.Probe(ctx, "testdata/clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	var cat struct {
		Filters []struct{ ID string } `json:"filters"`
		Effects []struct{ ID string } `json:"effects"`
	}
	if err := json.Unmarshal(looksJSON, &cat); err != nil {
		t.Fatal(err)
	}
	var looks []Look
	for i, fl := range cat.Filters {
		looks = append(looks, Look{Filter: fl.ID, Smooth: float64(i%3) / 2, Brighten: float64(i%2) / 2})
	}
	for _, e := range cat.Effects {
		looks = append(looks, Look{Effect: e.ID, Filter: "warm"})
	}
	// Face slimming runs frames through Go; with and without the rest.
	looks = append(looks, Look{Slim: 0.8}, Look{Slim: 0.5, Filter: "noir", Effect: "glow"})
	// Animated effects and masks (ADR 0050) are drawn in Go, alone and
	// after the rest of the look.
	looks = append(looks, Look{Mask: "crown"}, Look{Mask: "glasses", Effect: "hearts", Slim: 0.4})
	for _, l := range looks {
		name := fmt.Sprintf("%s-%s-%s-slim%.1f", l.Filter, l.Effect, l.Mask, l.Slim)
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			out, bp, err := f.Bake(ctx, "testdata/clip.mp4", p, l, dir)
			if err != nil {
				t.Fatal(err)
			}
			if !(strings.HasSuffix(out, "baked.mkv") || strings.HasSuffix(out, "decorated.mkv")) || bp.Format != "matroska" || bp.HasAudio != p.HasAudio {
				t.Fatalf("baked %s %+v", out, bp)
			}
			if bp.DurationMS < p.DurationMS-200 || bp.Width < p.Width-2 || bp.Height != p.Height {
				t.Fatalf("baked probe %+v, source %+v", bp, p)
			}
			if _, err := f.Transcode(ctx, out, bp, filepath.Join(dir, "hls")); err != nil {
				t.Fatalf("transcode of baked file: %v", err)
			}
		})
	}
	// A neutral look returns the source untouched.
	if out, _, err := f.Bake(ctx, "testdata/clip.mp4", p, Look{}, t.TempDir()); err != nil || out != "testdata/clip.mp4" {
		t.Fatalf("neutral bake = %q, %v", out, err)
	}
}
