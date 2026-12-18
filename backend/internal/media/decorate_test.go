package media

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"flag"
	"io"
	"os"
	"testing"

	"github.com/benjipro-bayou/loop-media/backend/internal/media/face"
)

var updateDecor = flag.Bool("update-decor", false, "rewrite testdata/decor.json")

// decorCases are drawn on a flat grey frame and kept in testdata/decor.json,
// which the phone shader test (frontend/apps/mobile-client/scripts/
// look-shader.test.mjs) compares with what the shader draws.
var decorCases = []struct {
	Name string  `json:"name"`
	Look Look    `json:"look"`
	T    float64 `json:"t"`
}{
	{"snow", Look{Effect: "snow"}, 2.3},
	{"hearts", Look{Effect: "hearts"}, 4.1},
	{"sparkle", Look{Effect: "sparkle"}, 1.7},
	{"glasses", Look{Mask: "glasses"}, 0},
	{"crown", Look{Mask: "crown"}, 0},
	{"cat", Look{Mask: "cat"}, 0},
	{"blush", Look{Mask: "blush"}, 0},
}

const decorW, decorH = 90, 160

// The fixture's face, tilted a little: centre, width, eyes-to-chin.
var decorFace = face.Face{CX: 45, CY: 82, Size: 44, DownX: 0.2588, DownY: 0.9659}

func drawDecorCase(l Look, t float64) []byte {
	rgb := bytes.Repeat([]byte{128}, decorW*decorH*3)
	l.decor().frame(rgb, decorW, decorH, t, []face.Face{decorFace})
	return rgb
}

type decorFixture struct {
	W     int       `json:"w"`
	H     int       `json:"h"`
	Face  []float64 `json:"face"`
	Cases []struct {
		Name string  `json:"name"`
		Look Look    `json:"look"`
		T    float64 `json:"t"`
		RGB  string  `json:"rgb"` // gzip, then base64
	} `json:"cases"`
}

func TestDecorFixture(t *testing.T) {
	fx := decorFixture{W: decorW, H: decorH, Face: []float64{decorFace.CX, decorFace.CY, decorFace.Size, decorFace.DownX, decorFace.DownY}}
	for _, c := range decorCases {
		var z bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&z, gzip.BestCompression)
		_, _ = zw.Write(drawDecorCase(c.Look, c.T))
		_ = zw.Close()
		fx.Cases = append(fx.Cases, struct {
			Name string  `json:"name"`
			Look Look    `json:"look"`
			T    float64 `json:"t"`
			RGB  string  `json:"rgb"`
		}{c.Name, c.Look, c.T, base64.StdEncoding.EncodeToString(z.Bytes())})
	}
	if *updateDecor {
		b, _ := json.MarshalIndent(fx, "", " ")
		if err := os.WriteFile("testdata/decor.json", append(b, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile("testdata/decor.json")
	if err != nil {
		t.Fatal(err)
	}
	var saved decorFixture
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Cases) != len(decorCases) {
		t.Fatalf("fixture has %d cases, want %d (go test -run TestDecorFixture -update-decor)", len(saved.Cases), len(decorCases))
	}
	for i, c := range decorCases {
		raw, _ := base64.StdEncoding.DecodeString(saved.Cases[i].RGB)
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(zr)
		if !bytes.Equal(got, drawDecorCase(c.Look, c.T)) {
			t.Fatalf("%s: decorate.go no longer draws testdata/decor.json; if that is meant, run go test -run TestDecorFixture -update-decor and check the phone shader test", c.Name)
		}
	}
}

func changed(a []byte) (n int) {
	for i := 0; i < len(a); i += 3 {
		if a[i] != 128 || a[i+1] != 128 || a[i+2] != 128 {
			n++
		}
	}
	return n
}

func TestDecorAnimatedEffectsMove(t *testing.T) {
	for _, e := range []string{"snow", "hearts", "sparkle"} {
		a, b := drawDecorCase(Look{Effect: e}, 1.0), drawDecorCase(Look{Effect: e}, 1.5)
		if changed(a) == 0 || changed(b) == 0 {
			t.Fatalf("%s draws nothing", e)
		}
		if bytes.Equal(a, b) {
			t.Fatalf("%s does not move", e)
		}
		// Decorations cover a small part of the picture.
		if n := changed(a); n > decorW*decorH/3 {
			t.Fatalf("%s covers %d of %d pixels", e, n, decorW*decorH)
		}
	}
	// The same time draws the same frame (no random numbers).
	if !bytes.Equal(drawDecorCase(Look{Effect: "snow"}, 3), drawDecorCase(Look{Effect: "snow"}, 3)) {
		t.Fatal("snow is not repeatable")
	}
}

func TestDecorMasksFollowTheFace(t *testing.T) {
	for _, m := range []string{"glasses", "crown", "cat", "blush"} {
		rgb := drawDecorCase(Look{Mask: m}, 0)
		if changed(rgb) == 0 {
			t.Fatalf("%s draws nothing", m)
		}
		// Nothing far from the face.
		for y := 0; y < decorH; y++ {
			for x := 0; x < decorW; x++ {
				dx, dy := float64(x)+0.5-decorFace.CX, float64(y)+0.5-decorFace.CY
				if dx*dx+dy*dy < 1.8*1.8*decorFace.Size*decorFace.Size {
					continue
				}
				if o := (y*decorW + x) * 3; rgb[o] != 128 || rgb[o+1] != 128 || rgb[o+2] != 128 {
					t.Fatalf("%s drew at %d,%d, far from the face", m, x, y)
				}
			}
		}
		// No faces, no mask.
		empty := bytes.Repeat([]byte{128}, decorW*decorH*3)
		Look{Mask: m}.decor().frame(empty, decorW, decorH, 0, nil)
		if changed(empty) != 0 {
			t.Fatalf("%s drew without a face", m)
		}
	}
	// Glasses sit above the face centre (towards the eyes), blush below.
	at := func(rgb []byte, u, v float64) [3]byte {
		ax, ay := -decorFace.DownY, decorFace.DownX
		x := int(decorFace.CX + (u*ax+v*decorFace.DownX)*decorFace.Size)
		y := int(decorFace.CY + (u*ay+v*decorFace.DownY)*decorFace.Size)
		o := (y*decorW + x) * 3
		return [3]byte{rgb[o], rgb[o+1], rgb[o+2]}
	}
	if c := at(drawDecorCase(Look{Mask: "glasses"}, 0), 0, -0.1); c[0] > 40 {
		t.Fatalf("glasses bridge = %v", c)
	}
	if c := at(drawDecorCase(Look{Mask: "blush"}, 0), 0.27, 0.12); c[0] <= c[2]+10 {
		t.Fatalf("blush cheek = %v", c)
	}
	if c := at(drawDecorCase(Look{Mask: "crown"}, 0), 0, -0.72); c[0] < 180 || c[2] > 100 {
		t.Fatalf("crown jewel = %v", c)
	}
}

func TestLookDecor(t *testing.T) {
	if (Look{Effect: "vignette"}).decor().any() {
		t.Fatal("vignette is not drawn in Go")
	}
	if d := (Look{Effect: "snow", Mask: "cat"}).decor(); d.effect != effectSnow || d.mask != maskCat || !d.any() {
		t.Fatalf("decor = %+v", d)
	}
	if (Look{Mask: "x;y"}).Clean().Mask != "" || (Look{Mask: "crown"}).Neutral() {
		t.Fatal("masks must be checked and count")
	}
}
