package organize

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
	_ "golang.org/x/image/webp"

	"magpie/internal/core/config"
)

type badgeStyle struct {
	Text string
	Bg   color.RGBA
	Fg   color.RGBA
}

var builtInBadges = map[string]badgeStyle{
	"subtitle":   {Text: "SUB", Bg: color.RGBA{R: 217, G: 48, B: 37, A: 235}, Fg: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
	"uncensored": {Text: "UNC", Bg: color.RGBA{R: 230, G: 126, B: 34, A: 235}, Fg: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
	"cracked":    {Text: "CRACK", Bg: color.RGBA{R: 142, G: 68, B: 173, A: 235}, Fg: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
	"leaked":     {Text: "LEAK", Bg: color.RGBA{R: 211, G: 84, B: 0, A: 235}, Fg: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
	"8k":         {Text: "8K", Bg: color.RGBA{R: 22, G: 119, B: 255, A: 235}, Fg: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
	"4k":         {Text: "4K", Bg: color.RGBA{R: 22, G: 119, B: 255, A: 235}, Fg: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
	"1440p":      {Text: "2K", Bg: color.RGBA{R: 22, G: 119, B: 255, A: 235}, Fg: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
	"1080p":      {Text: "1080P", Bg: color.RGBA{R: 41, G: 128, B: 185, A: 235}, Fg: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
	"720p":       {Text: "720P", Bg: color.RGBA{R: 52, G: 152, B: 219, A: 235}, Fg: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
	"480p":       {Text: "SD", Bg: color.RGBA{R: 127, G: 140, B: 141, A: 235}, Fg: color.RGBA{R: 255, G: 255, B: 255, A: 255}},
}

func renderTextBadge(style badgeStyle, targetHeight int) image.Image {
	// Render crisp bitmap text on a small canvas, then scale cleanly to targetHeight.
	baseW := len(style.Text)*7 + 12
	baseH := 21
	base := image.NewRGBA(image.Rect(0, 0, baseW, baseH))
	draw.Draw(base, base.Bounds(), &image.Uniform{C: style.Bg}, image.Point{}, draw.Src)

	d := &font.Drawer{
		Dst:  base,
		Src:  image.NewUniform(style.Fg),
		Face: basicfont.Face7x13,
		Dot:  fixed.P(6, 15),
	}
	d.DrawString(style.Text)

	if targetHeight < 18 {
		targetHeight = 18
	}
	targetW := int(float64(baseW) * float64(targetHeight) / float64(baseH))
	if targetW < 24 {
		targetW = 24
	}
	scaled := image.NewRGBA(image.Rect(0, 0, targetW, targetHeight))
	xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), base, base.Bounds(), draw.Over, nil)
	return scaled
}

func loadCustomOrBuiltInBadge(name string, targetHeight int, customDir string) image.Image {
	key := strings.ToLower(strings.TrimSpace(name))
	if customDir != "" {
		customPath := filepath.Join(customDir, key+".png")
		if f, err := os.Open(customPath); err == nil {
			defer f.Close()
			if img, _, decErr := image.Decode(f); decErr == nil {
				b := img.Bounds()
				if b.Dy() > 0 {
					w := int(float64(b.Dx()) * float64(targetHeight) / float64(b.Dy()))
					if w < 1 {
						w = 1
					}
					scaled := image.NewRGBA(image.Rect(0, 0, w, targetHeight))
					xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), img, b, draw.Over, nil)
					return scaled
				}
			}
		}
	}

	style, ok := builtInBadges[key]
	if !ok {
		return nil
	}
	return renderTextBadge(style, targetHeight)
}

func copyRawFile(srcPath, dstPath string) error {
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// ApplyWatermarks copies srcPath to dstPath, overlaying corner badges when wmCfg.Enabled.
// The source image in data/resources is never modified.
func ApplyWatermarks(srcPath, dstPath string, badges []string, wmCfg config.WatermarkConfig, customDir string) error {
	if !wmCfg.Enabled || len(badges) == 0 {
		return copyRawFile(srcPath, dstPath)
	}

	f, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open source image: %w", err)
	}
	srcImg, _, decErr := image.Decode(f)
	_ = f.Close()
	if decErr != nil {
		// Fall back to plain file copy if image format is unsupported.
		return copyRawFile(srcPath, dstPath)
	}

	bounds := srcImg.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), srcImg, bounds.Min, draw.Src)

	scale := wmCfg.Scale
	if scale < 0.03 || scale > 0.25 {
		scale = 0.08
	}
	badgeH := int(float64(bounds.Dy()) * scale)
	if badgeH < 20 {
		badgeH = 20
	}
	pad := badgeH / 4
	if pad < 6 {
		pad = 6
	}

	var rendered []image.Image
	for _, bName := range badges {
		if img := loadCustomOrBuiltInBadge(bName, badgeH, customDir); img != nil {
			rendered = append(rendered, img)
		}
	}

	pos := wmCfg.Position
	if pos == "" {
		pos = "top-left"
	}

	curX := pad
	if strings.HasSuffix(pos, "right") {
		curX = bounds.Dx() - pad
	}
	y := pad
	if strings.HasPrefix(pos, "bottom") {
		y = bounds.Dy() - pad - badgeH
	}

	for _, badge := range rendered {
		bw := badge.Bounds().Dx()
		bh := badge.Bounds().Dy()
		var x int
		if strings.HasSuffix(pos, "right") {
			x = curX - bw
			curX = x - pad
		} else {
			x = curX
			curX = x + bw + pad
		}
		dstRect := image.Rect(x, y, x+bw, y+bh)
		draw.Draw(canvas, dstRect, badge, badge.Bounds().Min, draw.Over)
	}

	if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dstPath)
	if err != nil {
		return err
	}

	var encErr error
	if strings.EqualFold(filepath.Ext(dstPath), ".png") {
		encErr = png.Encode(out, canvas)
	} else {
		encErr = jpeg.Encode(out, canvas, &jpeg.Options{Quality: 92})
	}
	if closeErr := out.Close(); encErr == nil && closeErr != nil {
		return closeErr
	}
	return encErr
}
