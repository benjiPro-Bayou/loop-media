// Package face finds faces in video frames for the face-slimming look
// (ADR 0039). The detector is the pixel-intensity-comparison cascade
// ("pico", Markuš et al.) as implemented by github.com/esimov/pigo
// (MIT, see LICENSE.pigo), trimmed to upright faces and rewritten without
// unsafe; facefinder is pigo's embedded cascade file.
package face

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"math"
	"sort"
)

//go:embed facefinder
var cascadeFile []byte

type cascade struct {
	codes     []int8
	preds     []float32
	thresh    []float32
	depth     int
	trees     int
	leafCount int
}

var std = mustUnpack(cascadeFile)

func mustUnpack(b []byte) *cascade {
	c, err := unpack(b)
	if err != nil {
		panic("face: " + err.Error())
	}
	return c
}

func unpack(b []byte) (*cascade, error) {
	if len(b) < 16 {
		return nil, errors.New("cascade too short")
	}
	pos := 8
	depth := int(binary.LittleEndian.Uint32(b[pos:]))
	trees := int(binary.LittleEndian.Uint32(b[pos+4:]))
	pos += 8
	if depth < 1 || depth > 16 || trees < 1 || trees > 10000 {
		return nil, errors.New("cascade header out of range")
	}
	leaves := 1 << depth
	codeLen := 4*leaves - 4
	if len(b) < pos+trees*(codeLen+4*leaves+4) {
		return nil, errors.New("cascade truncated")
	}
	c := &cascade{depth: depth, trees: trees, leafCount: leaves}
	for t := 0; t < trees; t++ {
		c.codes = append(c.codes, 0, 0, 0, 0)
		for _, v := range b[pos : pos+codeLen] {
			c.codes = append(c.codes, int8(v)) // #nosec G115 -- the cascade stores signed bytes
		}
		pos += codeLen
		for i := 0; i < leaves; i++ {
			c.preds = append(c.preds, math.Float32frombits(binary.LittleEndian.Uint32(b[pos:])))
			pos += 4
		}
		c.thresh = append(c.thresh, math.Float32frombits(binary.LittleEndian.Uint32(b[pos:])))
		pos += 4
	}
	return c, nil
}

func (c *cascade) classify(r, col, s int, px []uint8, dim int) float32 {
	r *= 256
	col *= 256
	root := 0
	var out float32
	for i := 0; i < c.trees; i++ {
		idx := 1
		for j := 0; j < c.depth; j++ {
			x1 := ((r+int(c.codes[root+4*idx+0])*s)>>8)*dim + ((col + int(c.codes[root+4*idx+1])*s) >> 8)
			x2 := ((r+int(c.codes[root+4*idx+2])*s)>>8)*dim + ((col + int(c.codes[root+4*idx+3])*s) >> 8)
			idx *= 2
			if px[x1] <= px[x2] {
				idx++
			}
		}
		out += c.preds[c.leafCount*i+idx-c.leafCount]
		if out <= c.thresh[i] {
			return -1
		}
		root += 4 * c.leafCount
	}
	return out - c.thresh[c.trees-1]
}

// Detection is a face: centre (Col, Row) and side Scale, in pixels of
// the searched image; Q is the cascade's confidence.
type Detection struct {
	Row, Col, Scale int
	Q               float32
}

// Find returns faces in a grayscale image (row-major, cols×rows), at
// least minSize pixels wide, best first, with Q above minQ.
func Find(gray []uint8, cols, rows, minSize int, minQ float32) []Detection {
	if len(gray) < cols*rows || cols < 8 || rows < 8 {
		return nil
	}
	maxSize := min(cols, rows)
	var dets []Detection
	for scale := max(minSize, 8); scale <= maxSize; scale = int(float64(scale) + math.Max(2, float64(scale)*0.1)) {
		step := max(int(0.1*float64(scale)), 1)
		off := scale/2 + 1
		for r := off; r <= rows-off; r += step {
			for c := off; c <= cols-off; c += step {
				if q := std.classify(r, c, scale, gray, cols); q > 0 {
					dets = append(dets, Detection{r, c, scale, q})
				}
			}
		}
	}
	out := cluster(dets, 0.2)
	kept := out[:0]
	for _, d := range out {
		if d.Q >= minQ {
			kept = append(kept, d)
		}
	}
	sort.Slice(kept, func(i, j int) bool { return kept[i].Q > kept[j].Q })
	return kept
}

func cluster(dets []Detection, iou float64) []Detection {
	sort.Slice(dets, func(i, j int) bool { return dets[i].Q < dets[j].Q })
	overlap := func(a, b Detection) float64 {
		r1, c1, s1 := float64(a.Row), float64(a.Col), float64(a.Scale)
		r2, c2, s2 := float64(b.Row), float64(b.Col), float64(b.Scale)
		or := math.Max(0, math.Min(r1+s1/2, r2+s2/2)-math.Max(r1-s1/2, r2-s2/2))
		oc := math.Max(0, math.Min(c1+s1/2, c2+s2/2)-math.Max(c1-s1/2, c2-s2/2))
		return or * oc / (s1*s1 + s2*s2 - or*oc)
	}
	used := make([]bool, len(dets))
	var out []Detection
	for i := range dets {
		if used[i] {
			continue
		}
		var r, c, s, n int
		var q float32
		for j := range dets {
			if overlap(dets[i], dets[j]) > iou {
				used[j] = true
				r += dets[j].Row
				c += dets[j].Col
				s += dets[j].Scale
				q += dets[j].Q
				n++
			}
		}
		if n > 0 {
			out = append(out, Detection{r / n, c / n, s / n, q})
		}
	}
	return out
}
