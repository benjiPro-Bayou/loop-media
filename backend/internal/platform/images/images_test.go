package images

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func photo(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{B: 255, A: 255} // blue at the sides
			if x >= (w-h)/2 && x < (w+h)/2 {
				c = color.RGBA{R: 255, A: 255} // red middle square
			}
			img.Set(x, y, c)
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestSquare(t *testing.T) {
	for _, tc := range []struct{ w, h, want int }{{900, 600, 400}, {300, 200, 200}} {
		out, err := Square(photo(t, tc.w, tc.h), 400)
		if err != nil {
			t.Fatal(err)
		}
		img, format, err := image.Decode(bytes.NewReader(out))
		if err != nil || format != "jpeg" || img.Bounds().Dx() != tc.want || img.Bounds().Dy() != tc.want {
			t.Fatalf("%dx%d: %s %v, %v", tc.w, tc.h, format, img.Bounds(), err)
		}
		for _, x := range []int{8, tc.want / 2, tc.want - 9} {
			if r, _, b, _ := img.At(x, tc.want/2).RGBA(); r>>8 < 220 || b>>8 > 40 {
				t.Fatalf("%dx%d: pixel %d is not from the middle: r=%d b=%d", tc.w, tc.h, x, r>>8, b>>8)
			}
		}
	}
}

func TestRefusesOtherFiles(t *testing.T) {
	for name, data := range map[string][]byte{"empty": nil, "text": []byte("not a photo"), "too wide": photo(t, MaxSide+1, 1), "too big": make([]byte, MaxBytes+1)} {
		if _, err := JPEG(data); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
