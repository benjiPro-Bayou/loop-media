// Package safety finds known child sexual abuse material (CSAM) in uploads
// by perceptual hash (ADR 0054, decision D6). It holds no images: only
// hashes from lists that hotlines such as NCMEC and IWF share with
// platforms, in the open PDQ format (Meta's ThreatExchange), and exact
// MD5s.
package safety

import (
	"encoding/hex"
	"errors"
	"image"
	"math"
	"math/bits"
)

// PDQ is a 256-bit PDQ perceptual hash.
type PDQ [32]byte

// Hex is the hash as ThreatExchange writes it: 64 hex digits, the
// highest 16-bit word first.
func (h PDQ) Hex() string { return hex.EncodeToString(h[:]) }

// ParsePDQ reads a 64-digit hex hash.
func ParsePDQ(s string) (PDQ, error) {
	var h PDQ
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return h, errors.New("safety: a PDQ hash is 64 hex digits")
	}
	copy(h[:], b)
	return h, nil
}

// Distance is the Hamming distance between two hashes (0 to 256).
func (h PDQ) Distance(o PDQ) int {
	d := 0
	for i := range h {
		d += bits.OnesCount8(h[i] ^ o[i])
	}
	return d
}

// setBit sets bit k (0..255) the way the reference Hash256 does: word
// k/16, bit k%16, words printed from 15 down to 0.
func (h *PDQ) setBit(k int) {
	word := k >> 4
	bit := uint(k & 15)
	// Word w occupies bytes (15-w)*2 (high byte) and (15-w)*2+1 (low byte).
	idx := (15-word)*2 + 1
	if bit >= 8 {
		idx--
		bit -= 8
	}
	h[idx] |= 1 << bit
}

const pdqDim = 64

var pdqDCT = func() [16][64]float32 {
	var d [16][64]float32
	scale := math.Sqrt(2.0 / 64.0)
	for i := 0; i < 16; i++ {
		for j := 0; j < 64; j++ {
			d[i][j] = float32(scale * math.Cos((math.Pi/2/64.0)*float64(i+1)*float64(2*j+1)))
		}
	}
	return d
}()

// HashPDQ computes the PDQ hash of an image and its quality (0 to 100);
// hashes of quality under 50 are too flat to match reliably. A port of
// the reference implementation (pdq_hasher.cpp), checked against it in
// pdq_test.go.
func HashPDQ(img image.Image) (PDQ, int) {
	b := img.Bounds()
	rows, cols := b.Dy(), b.Dx()
	if rows <= 0 || cols <= 0 {
		return PDQ{}, 0
	}
	buf1 := make([]float32, rows*cols)
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			buf1[y*cols+x] = 0.299*float32(r>>8) + 0.587*float32(g>>8) + 0.114*float32(bl>>8)
		}
	}
	return hashLuma(buf1, rows, cols)
}

func hashLuma(buf1 []float32, rows, cols int) (PDQ, int) {
	buf2 := make([]float32, rows*cols)
	wr := (cols + 2*pdqDim - 1) / (2 * pdqDim)
	wc := (rows + 2*pdqDim - 1) / (2 * pdqDim)
	for range 2 {
		for i := 0; i < rows; i++ {
			box1D(buf1[i*cols:], buf2[i*cols:], cols, 1, wr)
		}
		for j := 0; j < cols; j++ {
			box1D(buf2[j:], buf1[j:], rows, cols, wc)
		}
	}
	var d [64][64]float32
	for i := 0; i < 64; i++ {
		ini := int(((float64(i) + 0.5) * float64(rows)) / 64)
		for j := 0; j < 64; j++ {
			inj := int(((float64(j) + 0.5) * float64(cols)) / 64)
			d[i][j] = buf1[ini*cols+inj]
		}
	}
	quality := pdqQuality(&d)

	var t [16][64]float32
	for i := 0; i < 16; i++ {
		for j := 0; j < 64; j++ {
			var s float32
			for k := 0; k < 64; k++ {
				s += pdqDCT[i][k] * d[k][j]
			}
			t[i][j] = s
		}
	}
	var c [256]float32
	for i := 0; i < 16; i++ {
		for j := 0; j < 16; j++ {
			var s float32
			for k := 0; k < 64; k++ {
				s += t[i][k] * pdqDCT[j][k]
			}
			c[i*16+j] = s
		}
	}
	median := torben(c[:])
	var h PDQ
	for k, v := range c {
		if v > median {
			h.setBit(k)
		}
	}
	return h, quality
}

func box1D(in, out []float32, n, stride, full int) {
	half := (full + 2) / 2
	p1 := half - 1
	p2 := full - half + 1
	p3 := n - full
	p4 := half - 1
	li, ri, oi := 0, 0, 0
	var sum float32
	cur := 0
	for range p1 {
		sum += in[ri]
		cur++
		ri += stride
	}
	for range p2 {
		sum += in[ri]
		cur++
		out[oi] = sum / float32(cur)
		ri += stride
		oi += stride
	}
	for range p3 {
		sum += in[ri]
		sum -= in[li]
		out[oi] = sum / float32(cur)
		li += stride
		ri += stride
		oi += stride
	}
	for range p4 {
		sum -= in[li]
		cur--
		out[oi] = sum / float32(cur)
		li += stride
		oi += stride
	}
}

func pdqQuality(d *[64][64]float32) int {
	sum := 0
	for i := 0; i < 63; i++ {
		for j := 0; j < 64; j++ {
			sum += int(math.Abs(float64((d[i][j] - d[i+1][j]) * 100 / 255)))
		}
	}
	for i := 0; i < 64; i++ {
		for j := 0; j < 63; j++ {
			sum += int(math.Abs(float64((d[i][j] - d[i][j+1]) * 100 / 255)))
		}
	}
	return min(sum/90, 100)
}

func torben(m []float32) float32 {
	n := len(m)
	lo, hi := m[0], m[0]
	for _, v := range m[1:] {
		lo, hi = min(lo, v), max(hi, v)
	}
	var less, greater, equal int
	var guess, maxlt, mingt float32
	for {
		guess = (lo + hi) / 2
		less, greater, equal = 0, 0, 0
		maxlt, mingt = lo, hi
		for _, v := range m {
			switch {
			case v < guess:
				less++
				maxlt = max(maxlt, v)
			case v > guess:
				greater++
				mingt = min(mingt, v)
			default:
				equal++
			}
		}
		if less <= (n+1)/2 && greater <= (n+1)/2 {
			break
		} else if less > greater {
			hi = maxlt
		} else {
			lo = mingt
		}
	}
	switch {
	case less >= (n+1)/2:
		return maxlt
	case less+equal >= (n+1)/2:
		return guess
	default:
		return mingt
	}
}

// HashRGB hashes packed 8-bit RGB pixels (width*height*3 bytes).
func HashRGB(rgb []byte, width, height int) (PDQ, int) {
	if width <= 0 || height <= 0 || len(rgb) < width*height*3 {
		return PDQ{}, 0
	}
	buf := make([]float32, width*height)
	for i := range buf {
		buf[i] = 0.299*float32(rgb[3*i]) + 0.587*float32(rgb[3*i+1]) + 0.114*float32(rgb[3*i+2])
	}
	return hashLuma(buf, height, width)
}
