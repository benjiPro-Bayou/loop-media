package media

import (
	"math"

	"github.com/benjipro-bayou/loop-media/backend/internal/media/face"
)

// Animated effects and AR masks (ADR 0050), drawn on the finished picture
// after the colour and the other effects. The maths is shared, number for
// number, with decorate() in the phone shader (lookShader.ts): particles
// sit at golden-ratio (R2 sequence) positions with no random numbers, so the phone
// preview, the phone's LIVE stream and the server draw the same thing.
// The phone shader loops over every particle for every pixel; here each
// particle only touches the box where it can change a pixel, which gives
// the same result much faster.

// Effect and mask numbers, as in looks.json order (shader: effect, mask).
const (
	effectSnow    = 7
	effectHearts  = 8
	effectSparkle = 9

	maskGlasses = 1
	maskCrown   = 2
	maskCat     = 3
	maskBlush   = 4
)

const (
	phi1 = 0.6180339887
	phi2 = 0.7548776662
	phi3 = 0.5698402910
	phi4 = 0.3819660113
	tau  = 6.2831853
)

func fr(x float64) float64 { return x - math.Floor(x) }

func smoothstepF(e0, e1, x float64) float64 {
	t := math.Min(1, math.Max(0, (x-e0)/(e1-e0)))
	return t * t * (3 - 2*t)
}

// decor is what decorate draws for one look.
type decor struct {
	effect, mask int
}

func (l Look) decor() decor {
	l = l.Clean()
	return decor{effect: effectIndex[l.Effect], mask: maskIndex[l.Mask]}
}

func (d decor) animated() bool { return d.effect >= effectSnow }

func (d decor) any() bool { return d.animated() || d.mask > 0 }

// frame draws on a packed RGB frame (display pixels, w×h) at time t
// seconds, with the faces found in it.
func (d decor) frame(rgb []byte, w, h int, t float64, faces []face.Face) {
	m := float64(min(w, h))
	W, H := float64(w), float64(h)
	switch d.effect {
	case effectSnow:
		for k := 1; k <= 40; k++ {
			fk := float64(k)
			kk := fk * fk
			r := m * (0.004 + 0.006*fr(kk*phi4))
			x := fr(0.5+fk*phi2)*W + 0.02*m*math.Sin(tau*(t*0.25+fr(kk*phi3)))
			y := fr(fr(0.5+fk*phi3)+t*(0.05+0.05*fr(kk*phi1)))*(H+2*r) - r
			box(rgb, w, h, x, y, r, r, func(qx, qy float64, c *[3]float64) {
				a := 1 - smoothstepF(r*0.5, r, math.Hypot(qx-x, qy-y))
				mix(c, [3]float64{1, 1, 1}, a*0.9)
			})
		}
	case effectHearts:
		for k := 1; k <= 12; k++ {
			fk := float64(k)
			kk := fk * fk
			r := m * (0.03 + 0.02*fr(kk*phi4))
			prog := fr(fr(0.5+fk*phi3) + t*(0.08+0.06*fr(kk*phi1)))
			y := H + r - prog*(H+2*r)
			x := fr(0.5+fk*phi2)*W + 0.04*m*math.Sin(tau*(t*0.3+fr(kk*phi2)))
			alpha := 0.9 * (1 - smoothstepF(0.7, 1.0, prog))
			box(rgb, w, h, x, y, 1.6*r, 1.6*r, func(qx, qy float64, c *[3]float64) {
				mix(c, [3]float64{1.0, 0.36, 0.55}, alpha*heart((qx-x)/r, -(qy-y)/r))
			})
		}
	case effectSparkle:
		for k := 1; k <= 18; k++ {
			fk := float64(k)
			kk := fk * fk
			x, y := fr(0.5+fk*phi2)*W, fr(0.5+fk*phi3)*H
			r := m * (0.02 + 0.02*fr(kk*phi4))
			b := math.Pow(math.Max(0, math.Sin(tau*(t*(0.4+0.6*fr(kk*phi1))+fr(kk*phi3)))), 4)
			if b <= 0 {
				continue
			}
			box(rgb, w, h, x, y, 3*r, 3*r, func(qx, qy float64, c *[3]float64) {
				s := b * sparkle((qx-x)/r, (qy-y)/r)
				c[0] = math.Min(1, c[0]+s)
				c[1] = math.Min(1, c[1]+s*0.95)
				c[2] = math.Min(1, c[2]+s*0.8)
			})
		}
	}
	if d.mask == 0 {
		return
	}
	for i, f := range faces {
		if i == 2 {
			break
		}
		if f.Size < 4 {
			continue
		}
		r := 1.25 * f.Size
		box(rgb, w, h, f.CX, f.CY, r, r, func(qx, qy float64, c *[3]float64) {
			ax, ay := -f.DownY, f.DownX
			rx, ry := qx-f.CX, qy-f.CY
			maskAt(d.mask, (rx*ax+ry*ay)/f.Size, (rx*f.DownX+ry*f.DownY)/f.Size, c)
		})
	}
}

// heart is 1 inside the heart curve (x²+y²-1)³ - x²y³ <= 0, centred a
// little low so the shape sits on (0, 0), with a soft edge.
func heart(u, v float64) float64 {
	v += 0.25
	a := u*u + v*v - 1
	f := a*a*a - u*u*v*v*v
	return 1 - smoothstepF(-0.02, 0.02, f)
}

// sparkle is a four-point star: a soft core and two thin rays.
func sparkle(dx, dy float64) float64 {
	if math.Abs(dx) > 3 || math.Abs(dy) > 3 {
		return 0
	}
	return math.Exp(-(dx*dx+dy*dy)*8) + 0.7*math.Exp(-dx*dx*200-dy*dy*2) + 0.7*math.Exp(-dy*dy*200-dx*dx*2)
}

// maskAt draws mask at face coordinates u (across, in face widths) and v
// (eyes to chin, negative above the face centre).
func maskAt(mask int, u, v float64, c *[3]float64) {
	switch mask {
	case maskGlasses:
		for _, s := range []float64{-1, 1} {
			d := math.Hypot(u-s*0.21, v+0.08)
			if d < 0.12 {
				mix(c, [3]float64{0.05, 0.05, 0.08}, 0.35)
			}
			mix(c, [3]float64{0.08, 0.08, 0.1}, 1-smoothstepF(0.012, 0.022, math.Abs(d-0.12)))
		}
		if math.Abs(v+0.1) < 0.015 && math.Abs(u) < 0.09 {
			mix(c, [3]float64{0.08, 0.08, 0.1}, 1)
		}
	case maskCrown:
		gold := [3]float64{1.0, 0.78, 0.2}
		if math.Abs(u) < 0.36 && v >= -0.78 && v <= -0.66 {
			mix(c, gold, 1)
		}
		for _, k := range []float64{-1, 0, 1} {
			if v <= -0.78 && v >= -0.98 && math.Abs(u-k*0.24) <= 0.1*(v+0.98)/0.2 {
				mix(c, gold, 1)
			}
		}
		if math.Hypot(u, v+0.72) < 0.03 {
			mix(c, [3]float64{0.85, 0.1, 0.2}, 1)
		}
	case maskCat:
		for _, s := range []float64{-1, 1} {
			if v >= -0.98 && v <= -0.62 && math.Abs(u-s*0.33) <= 0.17*(v+0.98)/0.36 {
				mix(c, [3]float64{0.25, 0.2, 0.18}, 1)
				if v >= -0.9 && math.Abs(u-s*0.33) <= 0.09*(v+0.9)/0.28 {
					mix(c, [3]float64{1.0, 0.6, 0.7}, 1)
				}
			}
		}
		if (u/0.05)*(u/0.05)+((v-0.12)/0.035)*((v-0.12)/0.035) < 1 {
			mix(c, [3]float64{0.95, 0.45, 0.55}, 1)
		}
	case maskBlush:
		for _, s := range []float64{-1, 1} {
			du, dv := (u-s*0.27)/0.11, (v-0.12)/0.07
			mix(c, [3]float64{1.0, 0.45, 0.5}, 0.4*math.Exp(-(du*du+dv*dv)*1.5))
		}
	}
}

func mix(c *[3]float64, to [3]float64, a float64) {
	if a <= 0 {
		return
	}
	for i := range c {
		c[i] += (to[i] - c[i]) * a
	}
}

// box calls fn for every pixel centre within rx, ry of (cx, cy), with
// the pixel's colour as 0..1 values, and writes the result back.
func box(rgb []byte, w, h int, cx, cy, rx, ry float64, fn func(qx, qy float64, c *[3]float64)) {
	x0, x1 := max(0, int(math.Floor(cx-rx))), min(w-1, int(math.Ceil(cx+rx)))
	y0, y1 := max(0, int(math.Floor(cy-ry))), min(h-1, int(math.Ceil(cy+ry)))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			o := (y*w + x) * 3
			c := [3]float64{float64(rgb[o]) / 255, float64(rgb[o+1]) / 255, float64(rgb[o+2]) / 255}
			before := c
			fn(float64(x)+0.5, float64(y)+0.5, &c)
			if c == before {
				continue
			}
			for i := range 3 {
				rgb[o+i] = uint8(math.Round(math.Min(1, math.Max(0, c[i])) * 255))
			}
		}
	}
}
