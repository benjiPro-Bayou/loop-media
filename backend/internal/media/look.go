package media

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
)

// Look is the camera look a creator picked (ADR 0039): one colour filter
// with a strength, beauty smoothing and brightening, and one effect. The
// phone shows it live with a Skia shader; the worker bakes the same look
// into the video before the HLS ladder, so every rendition and the
// thumbnail carry it. Values outside the catalogue or 0..1 are ignored.
// Face slimming finds faces in every frame (package face) and warps them
// in Go before the rest of the chain.
type Look struct {
	Filter   string   `json:"filter,omitempty"`
	Strength *float64 `json:"strength,omitempty"` // filter strength, default 1
	Smooth   float64  `json:"smooth,omitempty"`
	Brighten float64  `json:"brighten,omitempty"`
	Slim     float64  `json:"slim,omitempty"` // face slimming
	Effect   string   `json:"effect,omitempty"`
	// Mask is an AR mask that follows faces (ADR 0050).
	Mask string `json:"mask,omitempty"`
}

// looks.json is the catalogue shared with the mobile app (a byte-identical
// copy lives in frontend/apps/mobile-client/src/lib; a test keeps them equal).
//
//go:embed looks.json
var looksJSON []byte

type catalogue struct {
	Filters []struct {
		ID  string  `json:"id"`
		Ops [][]any `json:"ops"`
	} `json:"filters"`
	Effects []struct {
		ID string `json:"id"`
	} `json:"effects"`
	Masks []struct {
		ID string `json:"id"`
	} `json:"masks"`
}

var (
	filterOps = map[string][][]any{}
	effects   = map[string]bool{}
	// effectIndex and maskIndex number the catalogue from 1, as the phone
	// shader does (lookShader.ts).
	effectIndex = map[string]int{}
	maskIndex   = map[string]int{}
)

func init() {
	var c catalogue
	if err := json.Unmarshal(looksJSON, &c); err != nil {
		panic("media: looks.json: " + err.Error())
	}
	for _, f := range c.Filters {
		filterOps[f.ID] = f.Ops
	}
	for i, e := range c.Effects {
		effects[e.ID] = true
		effectIndex[e.ID] = i + 1
	}
	for i, m := range c.Masks {
		maskIndex[m.ID] = i + 1
	}
}

// Clean drops unknown ids and clamps numbers to 0..1.
func (l Look) Clean() Look {
	clamp := func(v float64) float64 {
		if math.IsNaN(v) {
			return 0
		}
		return math.Min(1, math.Max(0, v))
	}
	out := Look{Smooth: clamp(l.Smooth), Brighten: clamp(l.Brighten), Slim: clamp(l.Slim)}
	if _, ok := filterOps[l.Filter]; ok {
		out.Filter = l.Filter
		s := 1.0
		if l.Strength != nil {
			s = clamp(*l.Strength)
		}
		out.Strength = &s
	}
	if effects[l.Effect] {
		out.Effect = l.Effect
	}
	if maskIndex[l.Mask] > 0 {
		out.Mask = l.Mask
	}
	return out
}

// Neutral reports whether the look changes nothing.
func (l Look) Neutral() bool {
	l = l.Clean()
	return (l.Filter == "" || *l.Strength == 0) && l.Smooth == 0 && l.Brighten == 0 && l.Slim == 0 && l.Effect == "" && l.Mask == ""
}

// Affine is a colour transform out = M·rgb + O on 0..1 values.
type Affine struct {
	M [3][3]float64
	O [3]float64
}

func identity() Affine {
	return Affine{M: [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}}
}

// then returns b applied after a.
func (a Affine) then(b Affine) Affine {
	var out Affine
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			for k := 0; k < 3; k++ {
				out.M[i][j] += b.M[i][k] * a.M[k][j]
			}
		}
		out.O[i] = b.O[i]
		for k := 0; k < 3; k++ {
			out.O[i] += b.M[i][k] * a.O[k]
		}
	}
	return out
}

// Rec. 709 luma weights, as the phone shader uses.
var luma = [3]float64{0.2126, 0.7152, 0.0722}

func opAffine(op []any) Affine {
	n := func(i int) float64 {
		if i < len(op) {
			if f, ok := op[i].(float64); ok {
				return f
			}
		}
		return 0
	}
	a := identity()
	name, _ := op[0].(string)
	switch name {
	case "saturate":
		s := n(1)
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				a.M[i][j] = (1 - s) * luma[j]
				if i == j {
					a.M[i][j] += s
				}
			}
		}
	case "contrast":
		c := n(1)
		for i := 0; i < 3; i++ {
			a.M[i][i] = c
			a.O[i] = (1 - c) * 0.5
		}
	case "brightness":
		for i := 0; i < 3; i++ {
			a.O[i] = n(1)
		}
	case "channels":
		for i := 0; i < 3; i++ {
			a.M[i][i] = n(1 + i)
		}
	case "mix":
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				a.M[i][j] = n(1 + 3*i + j)
			}
		}
	case "sepia":
		s := n(1)
		sep := [3][3]float64{{0.393, 0.769, 0.189}, {0.349, 0.686, 0.168}, {0.272, 0.534, 0.131}}
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				a.M[i][j] = (1-s)*a.M[i][j] + s*sep[i][j]
			}
		}
	}
	return a
}

// Colour is the look's whole colour transform: the filter mixed with
// identity by its strength, then brightening.
func (l Look) Colour() Affine {
	l = l.Clean()
	out := identity()
	if l.Filter != "" {
		f := identity()
		for _, op := range filterOps[l.Filter] {
			f = f.then(opAffine(op))
		}
		s := *l.Strength
		id := identity()
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				out.M[i][j] = id.M[i][j] + s*(f.M[i][j]-id.M[i][j])
			}
			out.O[i] = s * f.O[i]
		}
	}
	if l.Brighten > 0 {
		k := 0.15 * l.Brighten
		b := Affine{M: [3][3]float64{{1 - k, 0, 0}, {0, 1 - k, 0}, {0, 0, 1 - k}}, O: [3]float64{k, k, k}}
		out = out.then(b)
	}
	return out
}

func (a Affine) isIdentity() bool {
	id := identity()
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			if math.Abs(a.M[i][j]-id.M[i][j]) > 1e-6 {
				return false
			}
		}
		if math.Abs(a.O[i]) > 1e-6 {
			return false
		}
	}
	return true
}

// writeCube writes the colour transform as a 33-point 3D LUT (.cube).
// FFmpeg's colorchannelmixer has no offsets and clips between steps, so a
// LUT is the exact match for the shader's clamp(M·rgb + O).
func (a Affine) writeCube(path string) error {
	const n = 33
	var b strings.Builder
	b.Grow(n * n * n * 27)
	fmt.Fprintf(&b, "LUT_3D_SIZE %d\n", n)
	for bi := 0; bi < n; bi++ {
		for gi := 0; gi < n; gi++ {
			for ri := 0; ri < n; ri++ {
				in := [3]float64{float64(ri) / (n - 1), float64(gi) / (n - 1), float64(bi) / (n - 1)}
				for i := 0; i < 3; i++ {
					v := a.O[i] + a.M[i][0]*in[0] + a.M[i][1]*in[1] + a.M[i][2]*in[2]
					if i > 0 {
						b.WriteByte(' ')
					}
					fmt.Fprintf(&b, "%.6f", math.Min(1, math.Max(0, v)))
				}
				b.WriteByte('\n')
			}
		}
	}
	return os.WriteFile(path, []byte(b.String()), 0o600)
}

// Geometry shared with the phone shader (src/lib/lookShader.ts), in
// pixels of the displayed (rotated) frame.
func smoothRadius(maxDim int32, s float64) float64 { return float64(maxDim) / 360 * (1 + 2*s) }
func smoothSigmaR(s float64) float64               { return 0.04 + 0.1*s }
func chromaShift(w int32) int                      { return max(2, int(math.Round(float64(w)*0.006))) }
func pixelBlock(maxDim int32) int                  { return max(4, int(math.Round(float64(maxDim)/72))) }
func glowSigma(maxDim int32) float64               { return float64(maxDim) / 120 }

// filterGraph returns the FFmpeg -vf chain for the look on a w×h
// displayed frame, or "" for a neutral look. cube is the LUT path the
// caller writes when the chain uses it. Every value is a number this
// function formats or a fixed name: no request text reaches FFmpeg.
func (l Look) filterGraph(w, h int32, cube string) (string, bool) {
	l = l.Clean()
	maxDim := max(w, h)
	var parts []string
	switch l.Effect { // geometry first, as the shader samples
	case "mirror":
		parts = append(parts, "crop=floor(iw/4)*2:ih:0:0,split[lm0][lm1];[lm1]hflip[lm2];[lm0][lm2]hstack")
	case "pixelate":
		b := pixelBlock(maxDim)
		parts = append(parts, fmt.Sprintf("pixelize=w=%d:h=%d", b, b))
	case "chroma":
		n := chromaShift(w)
		parts = append(parts, fmt.Sprintf("rgbashift=rh=%d:bh=%d", -n, n))
	}
	if l.Smooth > 0 {
		parts = append(parts, fmt.Sprintf("bilateral=sigmaS=%.2f:sigmaR=%.3f",
			math.Min(512, smoothRadius(maxDim, l.Smooth)), smoothSigmaR(l.Smooth)))
	}
	useCube := !l.Colour().isIdentity()
	if useCube {
		parts = append(parts, "lut3d=file='"+cube+"':interp=trilinear")
	}
	switch l.Effect {
	case "vignette":
		parts = append(parts, "vignette=angle=PI/5")
	case "grain":
		parts = append(parts, "noise=alls=14:allf=t+u")
	case "glow":
		parts = append(parts, fmt.Sprintf("format=gbrp,split[lg0][lg1];[lg1]gblur=sigma=%.2f[lg2];[lg0][lg2]blend=all_mode=screen:all_opacity=0.45", glowSigma(maxDim)))
	}
	return strings.Join(parts, ","), useCube
}
