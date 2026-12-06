package renderer

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	imgpkg "github.com/sweetfish329/marp-tui/internal/image"
	"github.com/sweetfish329/marp-tui/internal/theme"
	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// FontOption represents an OS-installed font selectable for heading rasterization.
type FontOption struct {
	Name string
	Path string
}

type cachedHeadingEntry struct {
	rendered  string
	boxCellsW int
}

// HeadingSpan represents a styled text segment inside a Markdown heading.
type HeadingSpan struct {
	Text string
	Bold bool
}

// HeadingImageOptions configures vector heading rasterization and visual decorations.
type HeadingImageOptions struct {
	Spans       []HeadingSpan
	Level       int
	MaxCellsW   int
	ContentH    int
	FgHex       string
	AccentHex   string
	BgHex       string
	Center      bool
	ShowLeftBar bool
	Fit         bool
}

var (
	cachedHeadingOTFont   *opentype.Font
	headingFontOnce       sync.Once
	headingFontMu         sync.RWMutex
	customHeadingFontPath string
	customHeadingOTFont   *opentype.Font
	headingImageEnabled   = true
	headingRenderCacheMu  sync.RWMutex
	headingRenderCache    = make(map[string]cachedHeadingEntry)
)

func loadOTFontFromFile(path string) (*opentype.Font, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if col, err := opentype.ParseCollection(data); err == nil && col.NumFonts() > 0 {
		if f, err := col.Font(0); err == nil {
			return f, nil
		}
	}
	return opentype.Parse(data)
}

func getDefaultHeadingOTFont() *opentype.Font {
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
			if f, err := loadOTFontFromFile(p); err == nil {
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

func getHeadingOTFont() *opentype.Font {
	headingFontMu.RLock()
	custom := customHeadingOTFont
	headingFontMu.RUnlock()
	if custom != nil {
		return custom
	}
	return getDefaultHeadingOTFont()
}

// ClearHeadingRenderCache invalidates all cached rasterized heading images.
func ClearHeadingRenderCache() {
	headingRenderCacheMu.Lock()
	headingRenderCache = make(map[string]cachedHeadingEntry)
	headingRenderCacheMu.Unlock()
}

// SetHeadingFontPath switches the active heading font to the given TTF/OTF/TTC file path.
// Passing an empty string reverts to automatic OS font selection.
func SetHeadingFontPath(fontPath string) error {
	fontPath = strings.TrimSpace(fontPath)
	if fontPath == "" {
		headingFontMu.Lock()
		changed := customHeadingFontPath != "" || customHeadingOTFont != nil
		customHeadingFontPath = ""
		customHeadingOTFont = nil
		headingFontMu.Unlock()
		if changed {
			ClearHeadingRenderCache()
		}
		return nil
	}

	f, err := loadOTFontFromFile(fontPath)
	if err != nil {
		return fmt.Errorf("failed to load font %s: %w", fontPath, err)
	}

	headingFontMu.Lock()
	customHeadingFontPath = fontPath
	customHeadingOTFont = f
	headingFontMu.Unlock()
	ClearHeadingRenderCache()
	return nil
}

// GetHeadingFontPath returns the currently configured custom heading font path (empty if auto).
func GetHeadingFontPath() string {
	headingFontMu.RLock()
	defer headingFontMu.RUnlock()
	return customHeadingFontPath
}

// SetHeadingImageEnabled toggles vector font heading image rasterization globally.
func SetHeadingImageEnabled(enabled bool) {
	headingFontMu.Lock()
	headingImageEnabled = enabled
	headingFontMu.Unlock()
}

// IsHeadingImageEnabled reports whether vector font heading image rasterization is enabled.
func IsHeadingImageEnabled() bool {
	headingFontMu.RLock()
	defer headingFontMu.RUnlock()
	return headingImageEnabled
}

// ListInstalledFonts scans standard OS font directories and returns selectable TTF/OTF/TTC fonts,
// always starting with "Auto (OS Default)".
func ListInstalledFonts() []FontOption {
	dirs := osFontDirs()
	seen := make(map[string]bool)
	var found []FontOption

	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d == nil {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(d.Name()))
			if ext != ".ttf" && ext != ".otf" && ext != ".ttc" {
				return nil
			}
			key := strings.ToLower(p)
			if seen[key] {
				return nil
			}
			seen[key] = true
			base := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			found = append(found, FontOption{
				Name: base,
				Path: p,
			})
			return nil
		})
	}

	sort.Slice(found, func(i, j int) bool {
		ni := strings.ToLower(found[i].Name)
		nj := strings.ToLower(found[j].Name)
		if ni != nj {
			return ni < nj
		}
		return found[i].Path < found[j].Path
	})

	options := make([]FontOption, 0, len(found)+1)
	options = append(options, FontOption{
		Name: "Auto (OS Default)",
		Path: "",
	})
	options = append(options, found...)
	return options
}

func osFontDirs() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		dirs := []string{filepath.Join(os.Getenv("WINDIR"), "Fonts")}
		if dirs[0] == "Fonts" {
			dirs[0] = `C:\Windows\Fonts`
		}
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			dirs = append(dirs, filepath.Join(localAppData, "Microsoft", "Windows", "Fonts"))
		}
		return dirs
	case "darwin":
		dirs := []string{"/System/Library/Fonts", "/Library/Fonts"}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, "Library", "Fonts"))
		}
		return dirs
	default:
		dirs := []string{"/usr/share/fonts", "/usr/local/share/fonts"}
		if home != "" {
			dirs = append(dirs, filepath.Join(home, ".local", "share", "fonts"), filepath.Join(home, ".fonts"))
		}
		return dirs
	}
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

// headingCellHeight calculates the responsive heading height in terminal rows
// based on heading level (H1-H3) and the available slide content dimensions.
func headingCellHeight(level, maxCellsW, contentH int) int {
	h1, h2, h3 := 5, 3, 2
	if contentH > 0 {
		h1 = int(math.Round(float64(contentH) * 0.19))
		if h1 < 2 {
			h1 = 2
		} else if h1 > 7 {
			h1 = 7
		}

		h2 = int(math.Round(float64(contentH) * 0.12))
		if h2 < 2 {
			h2 = 2
		}
		if maxH2 := max(2, h1-1); h2 > maxH2 {
			h2 = maxH2
		}

		h3 = int(math.Round(float64(contentH) * 0.085))
		if h3 < 2 {
			h3 = 2
		}
		if h3 > 3 {
			h3 = 3
		}
		if h3 > h2 {
			h3 = h2
		}
	}

	if maxCellsW > 0 && maxCellsW < 40 {
		if h1 > 3 {
			h1 = 3
		}
		if h2 > 2 {
			h2 = 2
		}
		h3 = 2
	}

	switch level {
	case 1:
		return h1
	case 2:
		return h2
	default:
		return h3
	}
}

func cleanHeadingSpans(raw []HeadingSpan) ([]HeadingSpan, string) {
	var cleaned []HeadingSpan
	for _, sp := range raw {
		txt := removeEmojiRunes(sp.Text)
		if txt == "" {
			continue
		}
		cleaned = append(cleaned, HeadingSpan{Text: txt, Bold: sp.Bold})
	}
	// Trim leading whitespace on first span and trailing whitespace on last span
	for len(cleaned) > 0 {
		cleaned[0].Text = strings.TrimLeft(cleaned[0].Text, " \t")
		if cleaned[0].Text == "" {
			cleaned = cleaned[1:]
		} else {
			break
		}
	}
	for len(cleaned) > 0 {
		last := len(cleaned) - 1
		cleaned[last].Text = strings.TrimRight(cleaned[last].Text, " \t")
		if cleaned[last].Text == "" {
			cleaned = cleaned[:last]
		} else {
			break
		}
	}
	var full strings.Builder
	for _, sp := range cleaned {
		full.WriteString(sp.Text)
	}
	return cleaned, full.String()
}

func generateDecoratedHeadingImage(opts HeadingImageOptions, cellH, cellPxW, cellPxH int) (image.Image, int, int) {
	spans, fullText := cleanHeadingSpans(opts.Spans)
	if fullText == "" {
		return nil, 0, 0
	}

	if cellH <= 0 {
		cellH = headingCellHeight(opts.Level, opts.MaxCellsW, opts.ContentH)
	}
	fontRatio := 0.58
	switch opts.Level {
	case 1:
		fontRatio = 0.58
	case 2:
		fontRatio = 0.60
	default:
		fontRatio = 0.54
	}

	if cellPxW <= 0 {
		cellPxW = 10
	}
	if cellPxH <= 0 {
		cellPxH = 20
	}
	maxCellsW := opts.MaxCellsW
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

	// Reserve pixel space on the left for the vertical accent bar (matching text ██ / ▌ / ▍)
	barW := 0
	barGap := 0
	if opts.ShowLeftBar && !opts.Center {
		switch opts.Level {
		case 1:
			barW = max(6, int(math.Round(float64(cellPxW)*0.95)))
		case 2:
			barW = max(4, int(math.Round(float64(cellPxW)*0.55)))
		default:
			barW = max(3, int(math.Round(float64(cellPxW)*0.38)))
		}
		barGap = max(6, int(math.Round(float64(cellPxW)*0.85)))
	}
	leftReservePx := float64(barW + barGap)

	maxWPx := maxCellsW * cellPxW
	padPx := float64(max(8, cellPxW))
	availableW := math.Max(20.0, float64(maxWPx)-padPx*2-leftReservePx)

	adv := xfont.MeasureString(face, fullText)
	textW := float64(adv) / 64.0
	if opts.Fit && textW > 0 {
		// Auto-scaling heading (<!-- fit -->): scale up or down to fill slide width
		maxFitCellH := cellH
		if opts.ContentH > 0 {
			maxFitCellH = max(cellH, min(9, int(math.Round(float64(opts.ContentH)*0.34))))
		} else {
			maxFitCellH = max(cellH, 7)
		}
		maxFontPx := float64(maxFitCellH*cellPxH) * 0.72
		scale := availableW / textW
		targetFont := min(maxFontPx, max(10.0, fontSize*scale))
		if math.Abs(targetFont-fontSize) > 0.5 {
			if scaledFace, ok := newHeadingFace(targetFont); ok {
				_ = face.Close()
				face = scaledFace
				fontSize = targetFont
				adv = xfont.MeasureString(face, fullText)
				textW = float64(adv) / 64.0
				// Adjust canvas cell height to accommodate enlarged auto-scaled glyphs
				neededH := int(math.Ceil((fontSize / 0.72) / float64(cellPxH)))
				if neededH > cellH {
					cellH = min(maxFitCellH, neededH)
					hPx = cellH * cellPxH
				}
			}
		}
	} else if textW > availableW && textW > 0 {
		scale := availableW / textW
		fontSize = math.Max(10.0, fontSize*scale)
		if scaledFace, ok := newHeadingFace(fontSize); ok {
			_ = face.Close()
			face = scaledFace
			adv = xfont.MeasureString(face, fullText)
			textW = float64(adv) / 64.0
		}
	}

	boxCellsW := int(math.Ceil((textW + leftReservePx + padPx*2) / float64(cellPxW)))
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

	fgRGBA, err := theme.ParseHexColor(opts.FgHex)
	if err != nil {
		fgRGBA, _ = theme.ParseHexColor(opts.BgHex)
	}
	fgRGBA.A = 255

	accentRGBA := fgRGBA
	if opts.AccentHex != "" {
		if ac, err := theme.ParseHexColor(opts.AccentHex); err == nil {
			ac.A = 255
			accentRGBA = ac
		}
	}

	// Compute exact optical vertical centering from actual glyph ink bounds
	inkBounds, _ := xfont.BoundString(face, fullText)
	inkTop := float64(inkBounds.Min.Y) / 64.0
	inkBottom := float64(inkBounds.Max.Y) / 64.0
	inkH := inkBottom - inkTop
	baselineY := float64(hPx) * 0.72
	if inkH > 0 {
		baselineY = (float64(hPx)-inkH)/2.0 - inkTop
	}

	// Draw crisp vertical accent bar on the left for left-aligned headings
	if barW > 0 {
		barTop := max(2, int(math.Round(baselineY+inkTop-float64(hPx)*0.04)))
		barBot := min(hPx-2, int(math.Round(baselineY+inkBottom+float64(hPx)*0.04)))
		if barBot-barTop < max(6, hPx/3) {
			barTop = max(2, int(math.Round(float64(hPx)*0.15)))
			barBot = min(hPx-2, int(math.Round(float64(hPx)*0.85)))
		}
		barRect := image.Rect(2, barTop, min(wPx, 2+barW), barBot)
		draw.Draw(canvas, barRect, image.NewUniform(accentRGBA), image.Point{}, draw.Src)
	}

	startX := 2.0 + leftReservePx
	if opts.Center {
		startX = (float64(wPx) - textW) / 2.0
	}

	drawer := &xfont.Drawer{
		Dst:  canvas,
		Face: face,
		Dot: fixed.Point26_6{
			X: fixed.Int26_6(math.Round(startX * 64.0)),
			Y: fixed.Int26_6(math.Round(baselineY * 64.0)),
		},
	}
	for _, sp := range spans {
		if sp.Bold {
			drawer.Src = image.NewUniform(accentRGBA)
		} else {
			drawer.Src = image.NewUniform(fgRGBA)
		}
		drawer.DrawString(sp.Text)
	}

	return canvas, boxCellsW, cellH
}

// removeEmojiRunes removes color emoji codepoints and variation selectors while preserving spaces.
func removeEmojiRunes(s string) string {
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
	return b.String()
}

// formatOverlayBlock prefixes a pixel-layer graphic sequence with leftCols spaces for horizontal
// anchoring and appends \n\x1b[0m rows so Markdown layout reserves targetRows without collapsing.
func formatOverlayBlock(rendered string, leftCols, targetRows int) string {
	prefix := ""
	if leftCols > 0 {
		prefix = strings.Repeat(" ", leftCols)
	}
	result := prefix + rendered
	if lines := strings.Count(result, "\n") + 1; lines < targetRows {
		result += strings.Repeat("\n\x1b[0m", targetRows-lines)
	}
	return result
}

// RenderHeadingImageStyled renders a decorated, responsive vector font heading image with
// optional left accent bar and per-span bold highlight coloring, returning the sequence and cell width.
func RenderHeadingImageStyled(imgR *imgpkg.ImageRenderer, opts HeadingImageOptions) (string, int, bool) {
	if !IsHeadingImageEnabled() {
		return "", 0, false
	}
	spans, fullText := cleanHeadingSpans(opts.Spans)
	if fullText == "" || opts.MaxCellsW <= 0 || imgR == nil || !imgR.IsOverlayProtocol() {
		return "", 0, false
	}

	proto := imgR.GetProtocol()
	cellPxW, cellPxH := imgR.GetCellSize()
	targetCellH := headingCellHeight(opts.Level, opts.MaxCellsW, opts.ContentH)

	var spanKey strings.Builder
	for _, sp := range spans {
		if sp.Bold {
			spanKey.WriteByte('B')
		} else {
			spanKey.WriteByte('N')
		}
		spanKey.WriteByte(':')
		spanKey.WriteString(sp.Text)
		spanKey.WriteByte('|')
	}
	cacheKey := fmt.Sprintf("%s|%d|%d|%d|%d|%d|%s|%s|%s|%t|%t|%t|%s",
		spanKey.String(), opts.Level, opts.MaxCellsW, targetCellH, cellPxW, cellPxH,
		opts.FgHex, opts.AccentHex, opts.BgHex, opts.Center, opts.ShowLeftBar, opts.Fit, proto)

	headingRenderCacheMu.RLock()
	if cached, ok := headingRenderCache[cacheKey]; ok {
		headingRenderCacheMu.RUnlock()
		return cached.rendered, cached.boxCellsW, true
	}
	headingRenderCacheMu.RUnlock()

	img, boxCellsW, cellH := generateDecoratedHeadingImage(opts, targetCellH, cellPxW, cellPxH)
	if img == nil {
		return "", 0, false
	}

	rendered, err := imgR.RenderImage(img, boxCellsW, cellH, opts.BgHex)
	if err != nil || rendered == "" {
		return "", 0, false
	}

	leftCols := 0
	if opts.Center && boxCellsW < opts.MaxCellsW {
		leftCols = (opts.MaxCellsW - boxCellsW) / 2
	}

	result := formatOverlayBlock(rendered, leftCols, cellH)

	headingRenderCacheMu.Lock()
	if len(headingRenderCache) > 256 {
		headingRenderCache = make(map[string]cachedHeadingEntry)
	}
	headingRenderCache[cacheKey] = cachedHeadingEntry{rendered: result, boxCellsW: boxCellsW}
	headingRenderCacheMu.Unlock()

	return result, boxCellsW, true
}
