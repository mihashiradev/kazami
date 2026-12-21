package account

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	_ "image/gif" // supported formats
	"image/jpeg"
	_ "image/png" // a format of uploaded photos
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // a format of uploaded photos
)

const (
	avatarSide      = 160
	avatarQuality   = 86
	avatarMaxBytes  = 10 << 20
	avatarMaxPixels = 50_000_000 // a small file can unpack into gigabytes
)

func avatarURL(jpg []byte) string {
	if len(jpg) == 0 {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpg)
}

// makeAvatar decodes a data URL and draws the picture again as a small square JPEG.
// Nothing from the original file is kept: neither metadata nor hidden content.
func makeAvatar(dataURL string) (jpg []byte, problem string) {
	head, body, ok := strings.Cut(dataURL, ",")
	if !ok || !strings.HasPrefix(head, "data:image/") || !strings.HasSuffix(head, ";base64") {
		return nil, "profile.photo.notImage"
	}
	if base64.StdEncoding.DecodedLen(len(body)) > avatarMaxBytes+3 {
		return nil, "profile.photo.tooBig"
	}
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return nil, "profile.photo.broken"
	}
	conf, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || conf.Width < 1 || conf.Height < 1 {
		return nil, "profile.photo.broken"
	}
	if conf.Width > avatarMaxPixels/conf.Height {
		return nil, "profile.photo.tooBig"
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, "profile.photo.broken"
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	x, y := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	dst := image.NewRGBA(image.Rect(0, 0, avatarSide, avatarSide))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src) // JPEG has no transparency
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, image.Rect(x, y, x+side, y+side), draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: avatarQuality}); err != nil {
		return nil, "profile.photo.broken"
	}
	return out.Bytes(), ""
}
