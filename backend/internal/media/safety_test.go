package media

import (
	"context"
	"crypto/md5" // #nosec G501 -- test of the MD5 list lookup
	"encoding/hex"
	"errors"
	"image"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/events"
	"github.com/benjipro-bayou/loop-media/backend/internal/safety"
)

// sampling is a fake transcoder whose video is one frame of stripes.
type sampling struct{ fakeTranscoder }

func stripes() ([]byte, int, int) {
	w, h := 64, 96
	rgb := make([]byte, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := byte(0)
			if (x/8+y/12)%2 == 0 {
				v = 255
			}
			i := (y*w + x) * 3
			rgb[i], rgb[i+1], rgb[i+2] = v, v/2, 255-v
		}
	}
	return rgb, w, h
}

func (sampling) SampleFrames(_ context.Context, _ string, _ Probe, _ time.Duration, _ int, fn func(ms int32, rgb []byte, w, h int)) error {
	rgb, w, h := stripes()
	fn(0, rgb, w, h)
	fn(1000, rgb, w, h)
	return nil
}

func TestWorkerBlocksHashListMatches(t *testing.T) {
	rgb, fw, fh := stripes()
	frame, q := safety.HashRGB(rgb, fw, fh)
	if q < safety.MinQuality {
		t.Fatalf("test frame quality %d", q)
	}
	sum := md5.Sum([]byte("known bad bytes")) // #nosec G401 -- test
	list, err := safety.ParseList(strings.NewReader("pdq " + frame.Hex() + " ncmec\nmd5 " + hex.EncodeToString(sum[:]) + " iwf\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, content, source, kind string
	}{
		{"frame", "some video", "ncmec", "pdq"},
		{"file", "known bad bytes", "iwf", "md5"},
	} {
		w, st, out, id := newWorker(t, c.content, sampling{})
		w.HashList = list
		if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err != nil {
			t.Fatal(err)
		}
		if len(*out) != 1 || (*out)[0].subject != events.SubjectMediaRejected {
			t.Fatalf("%s: sent %+v", c.name, *out)
		}
		r := (*out)[0].payload.(events.MediaRejected)
		if r.Reason != events.RejectBlocked || r.Match == nil || r.Match.Source != c.source || r.Match.Kind != c.kind {
			t.Fatalf("%s: rejected %+v %+v", c.name, r, r.Match)
		}
		if len(st.put) != 0 || len(st.moved) != 1 || !strings.HasSuffix(st.moved[0], "-> restricted/evidence/videos/"+id.String()+"/original") {
			t.Fatalf("%s: put %v moved %v", c.name, st.put, st.moved)
		}
	}
	// Without a match the video is published.
	other, _ := safety.ParseList(strings.NewReader("pdq " + strings.Repeat("0f", 32) + "\n"))
	w, _, out, id := newWorker(t, "fine video", sampling{})
	w.HashList = other
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err != nil || len(*out) != 1 || (*out)[0].subject != events.SubjectMediaTranscoded {
		t.Fatalf("clean: %v %+v", err, *out)
	}
}

func TestFFmpegSampleFrames(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("ffmpeg is required in CI")
		}
		t.Skip("ffmpeg not installed")
	}
	f := FFmpeg{}
	p, err := f.Probe(context.Background(), "testdata/clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	var times []int32
	var size [2]int
	err = f.SampleFrames(context.Background(), "testdata/clip.mp4", p, time.Second, 120, func(ms int32, rgb []byte, w, h int) {
		times = append(times, ms)
		size = [2]int{w, h}
		if len(rgb) != w*h*3 {
			t.Errorf("frame of %d bytes for %dx%d", len(rgb), w, h)
		}
	})
	if err != nil || len(times) < 2 || times[1] != 1000 || size != [2]int{288, 512} {
		t.Fatalf("frames %v size %v err %v", times, size, err)
	}
}

type fakeClassifier struct {
	frames int
	scores map[string]float64
	err    error
}

func (f *fakeClassifier) Classify(_ context.Context, frames []image.Image) (map[string]float64, error) {
	f.frames = len(frames)
	return f.scores, f.err
}

func TestWorkerSendsClassifierScores(t *testing.T) {
	c := &fakeClassifier{scores: map[string]float64{"nudity": 0.93}}
	w, _, out, id := newWorker(t, "some video", sampling{})
	w.Classifier = c
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err != nil || len(*out) != 1 {
		t.Fatalf("%v %+v", err, *out)
	}
	r := (*out)[0].payload.(events.MediaTranscoded)
	if r.Labels["nudity"] != 0.93 || c.frames == 0 {
		t.Fatalf("labels %v from %d frames", r.Labels, c.frames)
	}
	// A failing classifier lets the video through unscored.
	c2 := &fakeClassifier{err: errors.New("down")}
	w, _, out, id = newWorker(t, "some video", sampling{})
	w.Classifier = c2
	if err := w.Handle(context.Background(), uuid.New(), events.SubjectVideoUploaded, uploadedEvent(id)); err != nil || len(*out) != 1 {
		t.Fatalf("%v %+v", err, *out)
	}
	if r := (*out)[0].payload.(events.MediaTranscoded); r.Labels != nil {
		t.Fatalf("labels after failure: %v", r.Labels)
	}
}
