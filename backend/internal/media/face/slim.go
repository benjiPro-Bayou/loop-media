package face

import "math"

// Face is a tracked face in display pixels: centre, size (face width)
// and the unit vector pointing from the eyes to the chin.
type Face struct {
	CX, CY, Size float64
	DownX, DownY float64
}

// Slim geometry, shared with the phone shader (lookShader.ts): an ellipse
// of radius 0.75 face widths centred 0.15 below the face centre, strongest
// at the jaw, pulling the cheeks towards the face's middle line.
const (
	slimRadius = 0.75
	slimCentre = 0.15
	slimGain   = 0.3
)

func smoothstep(e0, e1, x float64) float64 {
	t := math.Min(1, math.Max(0, (x-e0)/(e1-e0)))
	return t * t * (3 - 2*t)
}

// Offset returns where the slimmed picture at (x, y) samples the source,
// for slim strength 0..1.
func (f Face) Offset(x, y, slim float64) (float64, float64) {
	ax, ay := -f.DownY, f.DownX // across the face
	rx, ry := x-f.CX, y-f.CY
	across := rx*ax + ry*ay
	u := across / f.Size
	v := (rx*f.DownX + ry*f.DownY) / f.Size
	du, dv := u/slimRadius, (v-slimCentre)/slimRadius
	e := du*du + dv*dv
	if e >= 1 {
		return x, y
	}
	w := (1 - e) * (1 - e) * smoothstep(-0.25, 0.3, v) * slimGain * slim
	return x + ax*across*w, y + ay*across*w
}

// Warp writes src (packed RGB, w×h) slimmed around each face into dst,
// which must start as a copy of src. Only the faces' regions are touched.
func Warp(dst, src []byte, w, h int, faces []Face, slim float64) {
	if slim <= 0 {
		return
	}
	for _, f := range faces {
		if f.Size < 4 {
			continue
		}
		r := (slimRadius + slimCentre + 0.1) * f.Size
		x0, x1 := max(0, int(f.CX-r)), min(w-1, int(f.CX+r))
		y0, y1 := max(0, int(f.CY-r)), min(h-1, int(f.CY+r))
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				sx, sy := f.Offset(float64(x), float64(y), slim)
				if sx == float64(x) && sy == float64(y) {
					continue
				}
				sample(dst[(y*w+x)*3:], src, w, h, sx, sy)
			}
		}
	}
}

// sample writes the bilinear RGB sample of src at (x, y) into out.
func sample(out, src []byte, w, h int, x, y float64) {
	x = math.Min(float64(w-1), math.Max(0, x))
	y = math.Min(float64(h-1), math.Max(0, y))
	xi, yi := int(x), int(y)
	xj, yj := min(xi+1, w-1), min(yi+1, h-1)
	fx, fy := x-float64(xi), y-float64(yi)
	for c := 0; c < 3; c++ {
		a := float64(src[(yi*w+xi)*3+c])*(1-fx) + float64(src[(yi*w+xj)*3+c])*fx
		b := float64(src[(yj*w+xi)*3+c])*(1-fx) + float64(src[(yj*w+xj)*3+c])*fx
		out[c] = byte(math.Round(a*(1-fy) + b*fy))
	}
}

// Tracker smooths detections across frames, as the phone does: each new
// detection moves the nearest track halfway, and a track not seen for
// maxMissed detection rounds is dropped. At most two faces are kept.
type Tracker struct {
	tracks []tracked
}

type tracked struct {
	Face
	missed int
}

const maxMissed = 6

// Update feeds one detection round (display pixels) and returns the faces.
func (t *Tracker) Update(dets []Face) []Face {
	used := make([]bool, len(t.tracks))
	for _, d := range dets {
		best, bestDist := -1, math.MaxFloat64
		for i, tr := range t.tracks {
			if used[i] {
				continue
			}
			if dist := math.Hypot(d.CX-tr.CX, d.CY-tr.CY); dist < tr.Size && dist < bestDist {
				best, bestDist = i, dist
			}
		}
		if best < 0 {
			if len(t.tracks) < 2 {
				t.tracks = append(t.tracks, tracked{Face: d})
				used = append(used, true)
			}
			continue
		}
		tr := &t.tracks[best]
		tr.CX, tr.CY, tr.Size = (tr.CX+d.CX)/2, (tr.CY+d.CY)/2, (tr.Size+d.Size)/2
		dx, dy := (tr.DownX+d.DownX)/2, (tr.DownY+d.DownY)/2
		if n := math.Hypot(dx, dy); n > 0 {
			tr.DownX, tr.DownY = dx/n, dy/n
		}
		tr.missed = 0
		used[best] = true
	}
	kept := t.tracks[:0]
	for i, tr := range t.tracks {
		if !used[i] {
			tr.missed++
		}
		if tr.missed <= maxMissed {
			kept = append(kept, tr)
		}
	}
	t.tracks = kept
	out := make([]Face, len(kept))
	for i, tr := range kept {
		out[i] = tr.Face
	}
	return out
}

// Detect finds up to two upright faces in a packed RGB frame, searching a
// grayscale copy at most 480 pixels on its long side.
func Detect(rgb []byte, w, h int) []Face {
	step := max(1, (max(w, h)+479)/480)
	gw, gh := w/step, h/step
	gray := make([]uint8, gw*gh)
	for y := 0; y < gh; y++ {
		for x := 0; x < gw; x++ {
			p := ((y*step)*w + x*step) * 3
			gray[y*gw+x] = uint8((299*int(rgb[p]) + 587*int(rgb[p+1]) + 114*int(rgb[p+2])) / 1000) // #nosec G115 -- weighted mean of bytes fits a byte
		}
	}
	dets := Find(gray, gw, gh, max(16, min(gw, gh)/8), 5)
	var out []Face
	for _, d := range dets {
		if len(out) == 2 {
			break
		}
		s := float64(step)
		out = append(out, Face{CX: float64(d.Col) * s, CY: float64(d.Row) * s, Size: float64(d.Scale) * s, DownY: 1})
	}
	return out
}
