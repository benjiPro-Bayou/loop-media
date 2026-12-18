package media

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func needFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ffmpeg is required in CI")
		}
		t.Skip("ffmpeg not installed")
	}
}

func TestEditClean(t *testing.T) {
	e := Edit{Speed: 9, TrimStartMS: -5, TrimEndMS: -1, Voice: "alien",
		Texts:      []Text{{Text: " hi\nthere ", X: 2, Y: 0.2, Size: 5, Color: "red"}, {Text: "   "}},
		Stickers:   []Sticker{{Kind: "wow", X: 0.3, Y: 0.3}, {Kind: "nope"}},
		Captions:   []Caption{{Text: "ok", StartMS: 0, EndMS: 1000}, {Text: "bad", StartMS: 500, EndMS: 100}},
		DurationMS: 99999, Background: "plaid"}.Clean()
	if e.Speed != 0 || e.TrimStartMS != 0 || e.TrimEndMS != 0 || e.Voice != "" {
		t.Fatalf("timing = %+v", e)
	}
	if len(e.Texts) != 1 || e.Texts[0].Text != "hi there" || e.Texts[0].X != 0.5 || e.Texts[0].Size != 0.06 || e.Texts[0].Color != "#FFFFFF" {
		t.Fatalf("texts = %+v", e.Texts)
	}
	if len(e.Stickers) != 1 || len(e.Captions) != 1 || e.DurationMS != MaxPostMS || e.Background != "night" {
		t.Fatalf("edit = %+v", e)
	}
	if e.Retimes() || !e.Overlays() {
		t.Fatal("Retimes/Overlays wrong")
	}
	if got := atempo(3); strings.Join(got, ",") != "atempo=2,atempo=1.5000" {
		t.Fatalf("atempo(3) = %v", got)
	}
	if got := atempo(0.25); strings.Join(got, ",") != "atempo=0.5,atempo=0.5000" {
		t.Fatalf("atempo(0.25) = %v", got)
	}
	if w := wrap("the quick brown fox jumps over", 10); strings.Join(w, "|") != "the quick|brown fox|jumps over" {
		t.Fatalf("wrap = %v", w)
	}
	if !ethiopic("ሰላም loop") || ethiopic("hello") {
		t.Fatal("ethiopic detection")
	}
}

func TestFFmpegEdits(t *testing.T) {
	needFFmpeg(t)
	ctx := context.Background()
	f := FFmpeg{}
	p, err := f.Probe(ctx, "testdata/clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	for _, voice := range []string{"chipmunk", "deep", "robot", "echo", "megaphone"} {
		dir := t.TempDir()
		out, rp, err := f.Retime(ctx, "testdata/clip.mp4", p, Edit{Speed: 2, TrimStartMS: 200, Voice: voice}, dir)
		if err != nil {
			t.Fatalf("%s: %v", voice, err)
		}
		if out == "testdata/clip.mp4" || !rp.HasAudio || rp.DurationMS < 700 || rp.DurationMS > 1100 {
			t.Fatalf("%s: retimed = %+v (source %d ms)", voice, rp, p.DurationMS)
		}
	}
	dir := t.TempDir()
	e := Edit{Texts: []Text{{Text: "Hello Addis", X: 0.5, Y: 0.3, Box: true, StartMS: 0, EndMS: 1000}, {Text: "ሰላም", X: 0.5, Y: 0.5, Color: "#C9F25D"}},
		Stickers: []Sticker{{Kind: "wow", X: 0.8, Y: 0.15, Scale: 1.5}},
		Captions: []Caption{{Text: "a caption at the bottom", StartMS: 0, EndMS: 1500}}}
	out, op, err := f.Overlay(ctx, "testdata/clip.mp4", p, e, dir)
	if err != nil {
		t.Fatal(err)
	}
	if out == "testdata/clip.mp4" || op.Width != p.Width || !op.HasAudio {
		t.Fatalf("overlaid = %+v", op)
	}

	// Photo post from a PNG; text post from UTF-8 text.
	img := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for x := range 400 {
		for y := range 300 {
			img.Set(x, y, color.RGBA{uint8(x / 2), uint8(y), 120, 255})
		}
	}
	photo := filepath.Join(dir, "original-photo")
	pf, _ := os.Create(photo)
	_ = png.Encode(pf, img)
	_ = pf.Close()
	_, pp, err := f.RenderPhoto(ctx, photo, Edit{DurationMS: 3000}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if pp.Width != postW || pp.Height != postH || !pp.HasAudio || pp.DurationMS < 2900 || pp.DurationMS > 3200 {
		t.Fatalf("photo post = %+v", pp)
	}
	if _, _, err := f.RenderPhoto(ctx, "testdata/clip.mp4", Edit{}, t.TempDir()); err == nil {
		t.Fatal("a video was accepted as a photo")
	}
	text := filepath.Join(dir, "original-text")
	_ = os.WriteFile(text, []byte("Coffee ceremony tonight ☕\nቡና ተፈልቷል"), 0o600)
	_, tp, err := f.RenderText(ctx, text, Edit{Background: "lime"}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if tp.Width != postW || tp.DurationMS < 5900 {
		t.Fatalf("text post = %+v", tp)
	}
}
