package shop

import (
	"bytes"
	"image"
	"image/jpeg"
	_ "image/png" // PNG uploads are decoded too

	"github.com/benjipro-bayou/loop-media/backend/internal/platform/httpx"
)

// MaxImageBytes and MaxImageSide bound a product photo upload.
const (
	MaxImageBytes = 5 << 20
	MaxImageSide  = 4096
)

// normalizeImage decodes a JPEG or PNG and encodes it again as a JPEG.
// Only pixels survive: metadata (EXIF location included) and anything
// hidden after the image data are dropped, so the stored file is safe to
// serve without a virus scan (ADR 0037).
func normalizeImage(data []byte) ([]byte, error) {
	bad := httpx.Validation("", httpx.FieldError{Field: "body", Message: "must be a JPEG or PNG photo up to 5 MB and 4096 x 4096 pixels"})
	if len(data) == 0 || len(data) > MaxImageBytes {
		return nil, bad
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || (format != "jpeg" && format != "png") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > MaxImageSide || cfg.Height > MaxImageSide {
		return nil, bad
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, bad
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
