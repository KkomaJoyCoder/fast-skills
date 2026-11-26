package branding

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"
	"math"

	"golang.org/x/image/draw"
)

//go:embed app_icon.png
var appIconPNG []byte

//go:embed badge_icon.png
var badgeIconPNG []byte

// BadgePNG returns the full-bleed square spellbook artwork used inside the app UI.
func BadgePNG() []byte { return badgeIconPNG }

// Icon returns the macOS/desktop application icon PNG, or a monochrome template
// icon for the macOS menu bar when template is true.
func Icon(size int, template bool) []byte {
	if !template {
		if size <= 0 || size == 1024 {
			return appIconPNG
		}
		src, err := png.Decode(bytes.NewReader(appIconPNG))
		if err != nil {
			return appIconPNG
		}
		dst := image.NewNRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
		var buf bytes.Buffer
		if err := png.Encode(&buf, dst); err != nil {
			panic(err)
		}
		return buf.Bytes()
	}

	// Crisp monochrome menu-bar template icon (cute rounded spellbook + sparkle).
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	black := color.NRGBA{A: 255}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := (float64(x)+0.5)/float64(size), (float64(y)+0.5)/float64(size)
			// Rounded book cover outline
			bx := math.Max(math.Abs(px-0.5)-0.22, 0)
			by := math.Max(math.Abs(py-0.5)-0.27, 0)
			dist := math.Hypot(bx, by)
			inBook := dist <= 0.11
			inInner := dist <= 0.045
			// Spine line on left + center star gem
			spine := px >= 0.28 && px <= 0.34 && py >= 0.20 && py <= 0.80
			star := math.Abs(px-0.54)+math.Abs(py-0.48) < 0.10
			if (inBook && !inInner) || spine || star {
				img.SetNRGBA(x, y, black)
			}
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		panic(err)
	}
	return buffer.Bytes()
}
