package renderer

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"strings"
	"sync"

	imgpkg "github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/theme"
	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var (
	cachedHeadingOTFont  *opentype.Font
	headingFontOnce      sync.Once
	headingRenderCacheMu sync.RWMutex
	headingRenderCache   = make(map[string]string)
)

func getHeadingOTFont() *opentype.Font {
	headingFontOnce.Do(func() {
		candidates := []string{
			// Windows (Bold UI / Gothic fonts first for presentation impact)
			"C:\\Windows\\Fonts\\YuGothB.ttc",
			"C:\\Windows\\Fonts\\meiryob.ttc",
			"C:\\Windows\\Fonts\\segoeuib.ttf",
			"C:\\Windows\\Fonts\\meiryo.ttc",
			"C:\\Windows\\Fonts\\YuGothM.ttc",
			"C:\\Windows\\Fonts\\msgothic.ttc",
			"C:\\Windows\\Fonts\\arialbd.ttf",
			// macOS
			"/System/Library/Fonts/ヒラギノ角ゴシック W6.ttc",
			"/System/Library/Fonts/Hiragino Sans GB.ttc",
			"/System/Library/Fonts/PingFang.ttc",
			"/System/Library/Fonts/SFNS.ttf",
			"/Library/Fonts/Arial Bold.ttf",
			// Linux
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
			"/usr/share/fonts/truetype/noto/NotoSansCJK-Bold.ttc",
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
		}
		for _, p := range candidates {
			data, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			if col, err := opentype.ParseCollection(data); err == nil && col.NumFonts() > 0 {
				if f, err := col.Font(0); err == nil {
					cachedHeadingOTFont = f
					return
				}
			}
			if f, err := opentype.Parse(data); err == nil {
				cachedHeadingOTFont = f
				return
			}
		}
		if f, err := opentype.Parse(gobold.TTF); err == nil {
			cachedHeadingOTFont = f
		}
	})
	return cachedHeadingOTFont
}

func newHeadingFace(size float64) (xfont.Face, bool) {
	f := getHeadingOTFont()
	if f == nil {
		return nil, false
	}
	face, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: xfont.HintingFull,
	})
	if err != nil {
		return nil, false
	}
	return face, true
}

// GenerateHeadingImage creates an enlarged vector font image with a transparent background.
func GenerateHeadingImage(text string, level int, maxCellsW int, fgHex, bgHex string, center bool) (image.Image, int) {
	img, _, cellH := generateTightHeadingImage(text, level, maxCellsW, 14, 24, fgHex, bgHex, center)
	return img, cellH
}

func generateTightHeadingImage(text string, level int, maxCellsW, cellPxW, cellPxH int, fgHex, bgHex string, center bool) (image.Image, int, int) {
	cellH := 5
	fontRatio := 0.58
	switch level {
	case 1:
		cellH = 5
		fontRatio = 0.58
	case 2:
		cellH = 3
		fontRatio = 0.60
	default:
		cellH = 2
		fontRatio = 0.62
	}

	if cellPxW <= 0 {
		cellPxW = 10
	}
	if cellPxH <= 0 {
		cellPxH = 20
	}
	if maxCellsW < 4 {
		maxCellsW = 4
	}

	hPx := cellH * cellPxH
	fontSize := math.Max(12.0, float64(hPx)*fontRatio)

	face, loaded := newHeadingFace(fontSize)
	if !loaded {
		return nil, 0, 0
	}
	defer func() {
		if face != nil {
			_ = face.Close()
		}
	}()

	maxWPx := maxCellsW * cellPxW
	padPx := float64(max(8, cellPxW))
	availableW := math.Max(20.0, float64(maxWPx)-padPx*2)

	adv := xfont.MeasureString(face, text)
	textW := float64(adv) / 64.0
	if textW > availableW && textW > 0 {
		scale := math.Max(0.35, availableW/textW)
		fontSize *= scale
		if scaledFace, ok := newHeadingFace(fontSize); ok {
			_ = face.Close()
			face = scaledFace
			adv = xfont.MeasureString(face, text)
			textW = float64(adv) / 64.0
		}
	}

	boxCellsW := int(math.Ceil((textW + padPx*2) / float64(cellPxW)))
	if boxCellsW < 2 {
		boxCellsW = 2
	}
	if boxCellsW > maxCellsW {
		boxCellsW = maxCellsW
	}

	wPx := boxCellsW * cellPxW

	// Render onto a transparent RGBA canvas (Alpha=0) at exact 1:1 target pixel resolution
	canvas := image.NewRGBA(image.Rect(0, 0, wPx, hPx))
	draw.Draw(canvas, canvas.Bounds(), image.Transparent, image.Point{}, draw.Src)

	fgRGBA, err := theme.ParseHexColor(fgHex)
	if err != nil {
		fgRGBA, _ = theme.ParseHexColor(bgHex)
	}
	fgRGBA.A = 255

	// Compute exact optical vertical centering from actual glyph ink bounds
	inkBounds, _ := xfont.BoundString(face, text)
	inkTop := float64(inkBounds.Min.Y) / 64.0
	inkBottom := float64(inkBounds.Max.Y) / 64.0
	inkH := inkBottom - inkTop
	baselineY := float64(hPx) * 0.72
	if inkH > 0 {
		baselineY = (float64(hPx)-inkH)/2.0 - inkTop
	}

	startX := 2.0
	if center {
		startX = (float64(wPx) - textW) / 2.0
	}

	drawer := &xfont.Drawer{
		Dst:  canvas,
		Src:  image.NewUniform(fgRGBA),
		Face: face,
		Dot: fixed.Point26_6{
			X: fixed.Int26_6(math.Round(startX * 64.0)),
			Y: fixed.Int26_6(math.Round(baselineY * 64.0)),
		},
	}
	drawer.DrawString(text)

	return canvas, boxCellsW, cellH
}

// stripEmojiRunes removes color emoji codepoints and variation selectors that standard
// CJK/Latin vector fonts lack glyphs for (which would otherwise render as tofu boxes □).
func stripEmojiRunes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if (r >= 0x1F000 && r <= 0x1FAFF) ||
			(r >= 0x2600 && r <= 0x27BF) ||
			(r >= 0xFE00 && r <= 0xFE0F) ||
			r == 0x200D {
			continue
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// RenderHeadingImage renders an enlarged vector font heading image via the active pixel-layer
// terminal graphics protocol (Sixel, Kitty/Ghostty, or iTerm2).
func RenderHeadingImage(imgR *imgpkg.ImageRenderer, text string, level int, maxCellsW int, fgHex, bgHex string, center bool) (string, bool) {
	text = stripEmojiRunes(text)
	if text == "" || maxCellsW <= 0 || imgR == nil || !imgR.IsOverlayProtocol() {
		return "", false
	}

	proto := imgR.GetProtocol()
	cellPxW, cellPxH := imgR.GetCellSize()

	cacheKey := fmt.Sprintf("%s|%d|%d|%d|%d|%s|%s|%t|%s", text, level, maxCellsW, cellPxW, cellPxH, fgHex, bgHex, center, proto)
	headingRenderCacheMu.RLock()
	if cached, ok := headingRenderCache[cacheKey]; ok {
		headingRenderCacheMu.RUnlock()
		return cached, true
	}
	headingRenderCacheMu.RUnlock()

	img, boxCellsW, cellH := generateTightHeadingImage(text, level, maxCellsW, cellPxW, cellPxH, fgHex, bgHex, center)
	if img == nil {
		return "", false
	}

	rendered, err := imgR.RenderImage(img, boxCellsW, cellH, bgHex)
	if err != nil || rendered == "" {
		return "", false
	}

	leftCols := 0
	if center && boxCellsW < maxCellsW {
		leftCols = (maxCellsW - boxCellsW) / 2
	}

	// Prefix the first line with leftCols spaces so overlay extraction anchors at the exact centered column,
	// and append cellH-1 newlines so Markdown layout reserves the full vertical height.
	prefix := ""
	if leftCols > 0 {
		prefix = strings.Repeat(" ", leftCols)
	}
	result := prefix + rendered
	if lines := strings.Count(result, "\n") + 1; lines < cellH {
		// Use \x1b[0m on reserved height rows so compactBlankLines never collapses image height.
		result += strings.Repeat("\n\x1b[0m", cellH-lines)
	}

	headingRenderCacheMu.Lock()
	if len(headingRenderCache) > 256 {
		headingRenderCache = make(map[string]string)
	}
	headingRenderCache[cacheKey] = result
	headingRenderCacheMu.Unlock()

	return result, true
}
