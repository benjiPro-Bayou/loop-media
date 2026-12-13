package face

import (
	"math"
	"testing"
)

func TestCascadeLoads(t *testing.T) {
	if std.trees < 100 || std.depth < 1 || len(std.thresh) != std.trees {
		t.Fatalf("cascade: %d trees, depth %d", std.trees, std.depth)
	}
	if _, err := unpack(cascadeFile[:20]); err == nil {
		t.Fatal("a truncated cascade must be refused")
	}
}

func TestFindNothingInFlatImage(t *testing.T) {
	gray := make([]uint8, 320*240)
	for i := range gray {
		gray[i] = 128
	}
	if d := Find(gray, 320, 240, 20, 5); len(d) != 0 {
		t.Fatalf("faces in a flat image: %+v", d)
	}
	if d := Find(gray, 4, 4, 20, 5); d != nil {
		t.Fatal("tiny image must return nil")
	}
}

func TestOffset(t *testing.T) {
	f := Face{CX: 100, CY: 100, Size: 100, DownY: 1}
	// Outside the ellipse and on the middle line nothing moves.
	if x, y := f.Offset(10, 10, 1); x != 10 || y != 10 {
		t.Fatalf("outside moved to %v,%v", x, y)
	}
	if x, y := f.Offset(100, 130, 1); x != 100 || y != 130 {
		t.Fatalf("middle line moved to %v,%v", x, y)
	}
	// Jaw pixels sample further out on both sides (the face looks slimmer),
	// symmetrically, and more at the jaw than at the eyes.
	lx, _ := f.Offset(70, 130, 1)
	rx, _ := f.Offset(130, 130, 1)
	if !(lx < 70 && rx > 130) || math.Abs((70-lx)-(rx-130)) > 1e-9 {
		t.Fatalf("jaw samples %v / %v", lx, rx)
	}
	ex, _ := f.Offset(130, 80, 1)
	if ex-130 >= rx-130 {
		t.Fatalf("eyes moved %v, jaw %v", ex-130, rx-130)
	}
	// Strength 0 changes nothing; the mapping never folds.
	if x, _ := f.Offset(130, 130, 0); x != 130 {
		t.Fatal("slim 0 moved a pixel")
	}
	prev := -1.0
	for x := 0.0; x <= 200; x++ {
		sx, _ := f.Offset(x, 130, 1)
		if sx <= prev {
			t.Fatalf("mapping folds at x=%v", x)
		}
		prev = sx
	}
}

func TestWarp(t *testing.T) {
	w, h := 64, 64
	src := make([]byte, w*h*3)
	for x := 0; x < w; x++ { // vertical stripes: a horizontal ramp
		for y := 0; y < h; y++ {
			src[(y*w+x)*3] = byte(x * 4)
		}
	}
	dst := append([]byte(nil), src...)
	Warp(dst, src, w, h, nil, 1)
	Warp(dst, src, w, h, []Face{{CX: 32, CY: 32, Size: 30, DownY: 1}}, 0)
	for i := range dst {
		if dst[i] != src[i] {
			t.Fatal("no face or slim 0 must leave the frame alone")
		}
	}
	Warp(dst, src, w, h, []Face{{CX: 32, CY: 32, Size: 30, DownY: 1}}, 1)
	at := func(x, y int) byte { return dst[(y*w+x)*3] }
	if at(24, 38) >= src[(38*w+24)*3] || at(40, 38) <= src[(38*w+40)*3] {
		t.Fatal("jaw pixels should come from further out")
	}
	if at(2, 2) != src[(2*w+2)*3] {
		t.Fatal("pixels away from the face changed")
	}
}

func TestTracker(t *testing.T) {
	var tr Tracker
	got := tr.Update([]Face{{CX: 100, CY: 100, Size: 50, DownY: 1}})
	if len(got) != 1 {
		t.Fatal(got)
	}
	got = tr.Update([]Face{{CX: 110, CY: 100, Size: 60, DownY: 1}})
	if got[0].CX != 105 || got[0].Size != 55 {
		t.Fatalf("not smoothed: %+v", got[0])
	}
	// A third face is ignored; a lost face survives a few misses.
	tr.Update([]Face{{CX: 105, CY: 100, Size: 55, DownY: 1}, {CX: 400, CY: 100, Size: 50, DownY: 1}, {CX: 800, CY: 100, Size: 50, DownY: 1}})
	for i := 0; i < maxMissed; i++ {
		if len(tr.Update(nil)) != 2 {
			t.Fatal("tracks dropped too early")
		}
	}
	if len(tr.Update(nil)) != 0 {
		t.Fatal("tracks kept too long")
	}
}
