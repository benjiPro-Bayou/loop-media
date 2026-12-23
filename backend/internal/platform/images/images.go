// Package images makes uploaded photos safe to serve: they are decoded and
// encoded again, so only pixels survive. Metadata (EXIF location included)
// and anything hidden after the image data are dropped (ADR 0037).
package images

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png" // PNG uploads are decoded too
)

// MaxBytes and MaxSide bound a photo upload.
const (
	MaxBytes = 5 << 20
	MaxSide  = 4096
)

// ErrInvalid is returned for anything but a JPEG or PNG within the limits.
var ErrInvalid = errors.New("images: not a JPEG or PNG within the limits")

// InvalidMessage tells the uploader what ErrInvalid means.
const InvalidMessage = "must be a JPEG or PNG photo up to 5 MB and 4096 x 4096 pixels"

// JPEG re-encodes a photo at its own size.
func JPEG(data []byte) ([]byte, error) {
	img, err := decode(data)
	if err != nil {
		return nil, err
	}
	return encode(img)
}

// Square cuts the middle square out of a photo and scales it down to at
// most side x side pixels.
func Square(data []byte, side int) ([]byte, error) {
	img, err := decode(data)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	n := min(b.Dx(), b.Dy())
	src := image.NewRGBA(image.Rect(0, 0, n, n))
	// White behind transparent PNGs: a JPEG has no transparency.
	draw.Draw(src, src.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(src, src.Bounds(), img, image.Pt(b.Min.X+(b.Dx()-n)/2, b.Min.Y+(b.Dy()-n)/2), draw.Over)
	if n > side {
		src = shrink(src, side)
	}
	return encode(src)
}

func decode(data []byte) (image.Image, error) {
	if len(data) == 0 || len(data) > MaxBytes {
		return nil, ErrInvalid
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxSide || cfg.Height > MaxSide {
		return nil, ErrInvalid
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrInvalid
	}
	return img, nil
}

func encode(img image.Image) ([]byte, error) {
	var out bytes.Buffer
	err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 85})
	return out.Bytes(), err
}

// shrink averages the source pixels under each target pixel of an opaque
// square image.
func shrink(src *image.RGBA, side int) *image.RGBA {
	n := src.Bounds().Dx()
	out := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		y0, y1 := y*n/side, (y+1)*n/side
		for x := range side {
			x0, x1 := x*n/side, (x+1)*n/side
			var sum [3]int
			for sy := y0; sy < y1; sy++ {
				row := src.Pix[sy*src.Stride+x0*4 : sy*src.Stride+x1*4]
				for i := 0; i < len(row); i += 4 {
					sum[0] += int(row[i])
					sum[1] += int(row[i+1])
					sum[2] += int(row[i+2])
				}
			}
			count := (y1 - y0) * (x1 - x0)
			p := out.Pix[y*out.Stride+x*4:]
			for c := range sum {
				p[c] = uint8(sum[c] / count) // #nosec G115 -- an average of bytes
			}
			p[3] = 255
		}
	}
	return out
}
