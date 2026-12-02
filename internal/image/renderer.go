package image

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
)

// Protocol represents the terminal graphics protocol to use.
type Protocol string

const (
	ProtocolHalfBlock Protocol = "halfblock"
	ProtocolKitty     Protocol = "kitty"
	ProtocolITerm2    Protocol = "iterm2"
	ProtocolSixel     Protocol = "sixel"
)

// IsInsideMultiplexer reports whether the terminal is running inside a terminal multiplexer
// (tmux, Zellij, GNU screen, Herdr) that may intercept raw graphic sequences.
func IsInsideMultiplexer() bool {
	termProg := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	return os.Getenv("TMUX") != "" ||
		os.Getenv("ZELLIJ") != "" ||
		os.Getenv("STY") != "" ||
		os.Getenv("HERDR_PANE_ID") != "" ||
		os.Getenv("HERDR") != "" ||
		termProg == "herdr"
}

// DetectProtocol detects the best supported protocol from environment variables.
func DetectProtocol() Protocol {
	if IsInsideMultiplexer() {
		return ProtocolHalfBlock
	}

	termProg := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	term := strings.ToLower(os.Getenv("TERM"))

	// Ghostty and Kitty natively support the Kitty Graphics Protocol
	if os.Getenv("KITTY_WINDOW_ID") != "" ||
		os.Getenv("KITTY_PID") != "" ||
		os.Getenv("GHOSTTY_RESOURCES_DIR") != "" ||
		termProg == "ghostty" ||
		termProg == "kitty" ||
		strings.Contains(term, "ghostty") ||
		strings.Contains(term, "xterm-kitty") {
		return ProtocolKitty
	}

	// iTerm2 and WezTerm natively support inline images (OSC 1337)
	if termProg == "iterm.app" ||
		termProg == "wezterm" ||
		os.Getenv("ITERM_SESSION_ID") != "" ||
		os.Getenv("WEZTERM_EXECUTABLE") != "" {
		return ProtocolITerm2
	}

	// Windows Terminal (v1.22+) sets WT_SESSION and natively supports Sixel graphics
	if os.Getenv("WT_SESSION") != "" {
		return ProtocolSixel
	}

	return ProtocolHalfBlock
}

// ImageRenderer handles loading, resizing, and rendering images for the terminal.
type ImageRenderer struct {
	baseDir  string
	protocol Protocol
	autoMode bool
	cellPxW  int
	cellPxH  int
	cache    map[string]string
	imgCache map[string]image.Image
	mu       sync.RWMutex
	client   *http.Client
}

// NewImageRenderer creates a new ImageRenderer using automatic terminal protocol detection.
func NewImageRenderer(baseDir string) *ImageRenderer {
	return &ImageRenderer{
		baseDir:  baseDir,
		protocol: DetectProtocol(),
		autoMode: true,
		cellPxW:  10,
		cellPxH:  20,
		cache:    make(map[string]string),
		imgCache: make(map[string]image.Image),
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

// NewImageRendererWithProtocol creates an ImageRenderer pinned to a specific protocol.
func NewImageRendererWithProtocol(baseDir string, proto Protocol) *ImageRenderer {
	return &ImageRenderer{
		baseDir:  baseDir,
		protocol: proto,
		autoMode: false,
		cellPxW:  10,
		cellPxH:  20,
		cache:    make(map[string]string),
		imgCache: make(map[string]image.Image),
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

// UpgradeAutoProtocol upgrades the protocol when a terminal capability query confirms support.
func (r *ImageRenderer) UpgradeAutoProtocol(proto Protocol) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.autoMode || r.protocol != ProtocolHalfBlock || IsInsideMultiplexer() {
		return false
	}
	r.protocol = proto
	r.cache = make(map[string]string)
	return true
}

// GetProtocol returns the current rendering protocol.
func (r *ImageRenderer) GetProtocol() Protocol {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.protocol
}

// IsOverlayProtocol reports whether the active protocol renders on a pixel layer
// (Kitty, Sixel, iTerm2) rather than character cells (HalfBlock).
func (r *ImageRenderer) IsOverlayProtocol() bool {
	p := r.GetProtocol()
	return p == ProtocolKitty || p == ProtocolSixel || p == ProtocolITerm2
}

// SetCellSize updates the measured pixel dimensions of a single terminal character cell.
// Returns true if the cell size changed and caches were invalidated.
func (r *ImageRenderer) SetCellSize(pxW, pxH int) bool {
	if pxW < 4 || pxH < 8 || pxW > 128 || pxH > 256 {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cellPxW == pxW && r.cellPxH == pxH {
		return false
	}
	r.cellPxW = pxW
	r.cellPxH = pxH
	r.cache = make(map[string]string)
	return true
}

// GetCellSize returns the pixel width and height of a single terminal character cell.
func (r *ImageRenderer) GetCellSize() (int, int) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.cellPxW <= 0 || r.cellPxH <= 0 {
		return 10, 20
	}
	return r.cellPxW, r.cellPxH
}

// Render renders an image to fit within width and height cells.
// bgColor is used for alpha blending in HalfBlock mode.
func (r *ImageRenderer) Render(imgURL string, maxCellsW, maxCellsH int, bgHex string) (string, error) {
	if maxCellsW <= 0 || maxCellsH <= 0 {
		return "", nil
	}

	r.mu.RLock()
	proto := r.protocol
	cacheKey := fmt.Sprintf("%s:%d:%d:%s:%s", imgURL, maxCellsW, maxCellsH, bgHex, proto)
	if cached, ok := r.cache[cacheKey]; ok {
		r.mu.RUnlock()
		return cached, nil
	}
	r.mu.RUnlock()

	img, err := r.loadImage(imgURL)
	if err != nil {
		// Return placeholder on error
		placeholder := r.renderPlaceholder(imgURL, maxCellsW, maxCellsH, err.Error())
		return placeholder, err
	}

	rendered := r.renderByProtocol(img, maxCellsW, maxCellsH, bgHex, proto)

	r.mu.Lock()
	r.cache[cacheKey] = rendered
	r.mu.Unlock()

	return rendered, nil
}

// RenderImage renders an in-memory image.Image to fit within width and height cells.
func (r *ImageRenderer) RenderImage(img image.Image, maxCellsW, maxCellsH int, bgHex string) (string, error) {
	if maxCellsW <= 0 || maxCellsH <= 0 || img == nil {
		return "", nil
	}

	proto := r.GetProtocol()
	rendered := r.renderByProtocol(img, maxCellsW, maxCellsH, bgHex, proto)
	return rendered, nil
}

func (r *ImageRenderer) renderByProtocol(img image.Image, maxCellsW, maxCellsH int, bgHex string, proto Protocol) string {
	switch proto {
	case ProtocolKitty:
		return r.renderKitty(img, maxCellsW, maxCellsH)
	case ProtocolITerm2:
		return r.renderITerm2(img, maxCellsW, maxCellsH)
	case ProtocolSixel:
		return r.renderSixel(img, maxCellsW, maxCellsH, bgHex)
	default:
		return r.renderHalfBlock(img, maxCellsW, maxCellsH, bgHex)
	}
}

// RenderCover renders an image cropped to completely fill the target area (Cover mode).
func (r *ImageRenderer) RenderCover(imgURL string, targetCellsW, targetCellsH int, bgHex string) (string, error) {
	if targetCellsW <= 0 || targetCellsH <= 0 {
		return "", nil
	}

	r.mu.RLock()
	proto := r.protocol
	cacheKey := fmt.Sprintf("cover:%s:%d:%d:%s:%s", imgURL, targetCellsW, targetCellsH, bgHex, proto)
	if cached, ok := r.cache[cacheKey]; ok {
		r.mu.RUnlock()
		return cached, nil
	}
	r.mu.RUnlock()

	img, err := r.loadImage(imgURL)
	if err != nil {
		placeholder := r.renderPlaceholder(imgURL, targetCellsW, targetCellsH, err.Error())
		return placeholder, err
	}

	var rendered string
	switch proto {
	case ProtocolKitty, ProtocolITerm2, ProtocolSixel:
		cellW, cellH := r.GetCellSize()
		cropped := cropToAspect(img, targetCellsW*cellW, targetCellsH*cellH)
		rendered = r.renderByProtocol(cropped, targetCellsW, targetCellsH, bgHex, proto)
	default:
		rendered = r.renderHalfBlockCover(img, targetCellsW, targetCellsH, bgHex)
	}

	r.mu.Lock()
	r.cache[cacheKey] = rendered
	r.mu.Unlock()

	return rendered, nil
}

func (r *ImageRenderer) renderHalfBlockCover(img image.Image, targetCellsW, targetCellsH int, bgHex string) string {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW == 0 || srcH == 0 || targetCellsW <= 0 || targetCellsH <= 0 {
		return ""
	}
	bgCol := parseHex(bgHex)

	targetW := targetCellsW
	targetH := targetCellsH * 2

	scaleW := float64(targetW) / float64(srcW)
	scaleH := float64(targetH) / float64(srcH)
	scale := scaleW
	if scaleH > scaleW {
		scale = scaleH
	}

	newW := int(float64(srcW) * scale)
	newH := int(float64(srcH) * scale)
	if newW < targetW {
		newW = targetW
	}
	if newH < targetH {
		newH = targetH
	}
	if newH%2 != 0 {
		newH++
	}

	scaled := image.NewRGBA(image.Rect(0, 0, newW, newH))
	draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, bounds, draw.Over, nil)

	cropX := (newW - targetW) / 2
	cropY := (newH - targetH) / 2

	var sb strings.Builder
	for y := 0; y < targetH; y += 2 {
		for x := 0; x < targetW; x++ {
			cTop := scaled.At(cropX+x, cropY+y)
			cBottom := scaled.At(cropX+x, cropY+y+1)

			topR, topG, topB := blendAlpha(cTop, bgCol)
			botR, botG, botB := blendAlpha(cBottom, bgCol)

			sb.WriteString(fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", topR, topG, topB, botR, botG, botB))
		}
		sb.WriteString("\x1b[0m")
		if y+2 < targetH {
			sb.WriteString("\n")
		}
	}
	sb.WriteString("\x1b[0m")
	return sb.String()
}

func (r *ImageRenderer) loadImage(pathOrURL string) (image.Image, error) {
	r.mu.RLock()
	if cached, ok := r.imgCache[pathOrURL]; ok {
		r.mu.RUnlock()
		return cached, nil
	}
	r.mu.RUnlock()

	var reader io.Reader
	if strings.HasPrefix(pathOrURL, "http://") || strings.HasPrefix(pathOrURL, "https://") {
		resp, err := r.client.Get(pathOrURL)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	} else {
		// Local file
		targetPath := pathOrURL
		if !filepath.IsAbs(targetPath) && r.baseDir != "" {
			targetPath = filepath.Join(r.baseDir, targetPath)
		}
		f, err := os.Open(targetPath)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		data, err := io.ReadAll(f)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
	}

	img, _, err := image.Decode(reader)
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	r.imgCache[pathOrURL] = img
	r.mu.Unlock()

	return img, nil
}

// renderHalfBlock renders an image using ▀ characters with 24-bit TrueColor.
// 1 cell = 1 pixel wide by 2 pixels high.
func (r *ImageRenderer) renderHalfBlock(img image.Image, maxCellsW, maxCellsH int, bgHex string) string {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW == 0 || srcH == 0 {
		return ""
	}

	bgCol := parseHex(bgHex)

	// In terminal, characters typically have ~1:2 aspect ratio (twice as tall as wide).
	// With 1 cell = 1 pixel wide x 2 pixels high, the pixel aspect ratio in cells is 1:1.
	targetW := maxCellsW
	targetH := maxCellsH * 2 // 2 pixels per cell row

	// Scale to fit while preserving aspect ratio
	scaleW := float64(targetW) / float64(srcW)
	scaleH := float64(targetH) / float64(srcH)
	scale := scaleW
	if scaleH < scaleW {
		scale = scaleH
	}

	newW := int(float64(srcW) * scale)
	newH := int(float64(srcH) * scale)
	if newW < 1 {
		newW = 1
	}
	if newH < 1 {
		newH = 1
	}
	// Make height even so every cell has top and bottom half
	if newH%2 != 0 {
		newH++
	}

	// Resize using high quality CatmullRom
	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, draw.Over, nil)

	var sb strings.Builder
	for y := 0; y < newH; y += 2 {
		for x := 0; x < newW; x++ {
			cTop := dst.At(x, y)
			cBottom := dst.At(x, y+1)

			topR, topG, topB := blendAlpha(cTop, bgCol)
			botR, botG, botB := blendAlpha(cBottom, bgCol)

			// ▀ has foreground for top half, background for bottom half
			sb.WriteString(fmt.Sprintf("\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", topR, topG, topB, botR, botG, botB))
		}
		sb.WriteString("\x1b[0m")
		if y+2 < newH {
			sb.WriteString("\n")
		}
	}
	sb.WriteString("\x1b[0m")

	return sb.String()
}

func cropToAspect(img image.Image, targetW, targetH int) image.Image {
	if targetW <= 0 || targetH <= 0 {
		return img
	}
	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return img
	}

	srcAspect := float64(srcW) / float64(srcH)
	dstAspect := float64(targetW) / float64(targetH)

	cropW, cropH := srcW, srcH
	if srcAspect > dstAspect {
		cropW = max(1, int(float64(srcH)*dstAspect))
	} else if srcAspect < dstAspect {
		cropH = max(1, int(float64(srcW)/dstAspect))
	}

	offX := b.Min.X + (srcW-cropW)/2
	offY := b.Min.Y + (srcH-cropH)/2

	dst := image.NewRGBA(image.Rect(0, 0, cropW, cropH))
	draw.Draw(dst, dst.Bounds(), img, image.Point{X: offX, Y: offY}, draw.Src)
	return dst
}

func (r *ImageRenderer) scaleDownIfNeeded(img image.Image, maxW, maxH int) image.Image {
	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= maxW && srcH <= maxH {
		return img
	}
	scale := min(float64(maxW)/float64(srcW), float64(maxH)/float64(srcH))
	newW := max(1, int(float64(srcW)*scale))
	newH := max(1, int(float64(srcH)*scale))
	dst := image.NewRGBA(image.Rect(0, 0, newW, newH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

func (r *ImageRenderer) renderKitty(img image.Image, maxCellsW, maxCellsH int) string {
	cellPxW, cellPxH := r.GetCellSize()
	// Downscale oversized photos while keeping 1:1 vector heading images untouched
	prepared := r.scaleDownIfNeeded(img, min(1920, maxCellsW*cellPxW*2), min(1080, maxCellsH*cellPxH*2))

	var buf bytes.Buffer
	if err := png.Encode(&buf, prepared); err != nil {
		return r.renderHalfBlock(img, maxCellsW, maxCellsH, "#000000")
	}

	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())
	// Chunk into 4096-byte slices according to Kitty protocol.
	// q=2 suppresses terminal OK/error replies so Bubble Tea's input reader stays clean;
	// C=1 keeps the cursor stationary.
	var sb strings.Builder
	const chunkSize = 4096
	total := len(encoded)
	for i := 0; i < total; i += chunkSize {
		end := i + chunkSize
		m := 1
		if end >= total {
			end = total
			m = 0
		}
		chunk := encoded[i:end]
		if i == 0 {
			sb.WriteString(fmt.Sprintf("\x1b_Ga=T,q=2,C=1,f=100,c=%d,r=%d,m=%d;%s\x1b\\", maxCellsW, maxCellsH, m, chunk))
		} else {
			sb.WriteString(fmt.Sprintf("\x1b_Gq=2,m=%d;%s\x1b\\", m, chunk))
		}
	}
	return sb.String()
}

func (r *ImageRenderer) renderITerm2(img image.Image, maxCellsW, maxCellsH int) string {
	cellPxW, cellPxH := r.GetCellSize()
	prepared := r.scaleDownIfNeeded(img, min(1920, maxCellsW*cellPxW*2), min(1080, maxCellsH*cellPxH*2))

	var buf bytes.Buffer
	if err := png.Encode(&buf, prepared); err != nil {
		return r.renderHalfBlock(img, maxCellsW, maxCellsH, "#000000")
	}
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())
	return fmt.Sprintf("\x1b]1337;File=inline=1;width=%d;height=%d;preserveAspectRatio=1;doNotMoveCursor=1:%s\a", maxCellsW, maxCellsH, encoded)
}

func (r *ImageRenderer) renderSixel(img image.Image, maxCellsW, maxCellsH int, bgHex string) string {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW == 0 || srcH == 0 || maxCellsW <= 0 || maxCellsH <= 0 {
		return ""
	}

	cellPxW, cellPxH := r.GetCellSize()
	targetW := min(1600, maxCellsW*cellPxW)
	targetH := min(960, maxCellsH*cellPxH)

	scale := min(float64(targetW)/float64(srcW), float64(targetH)/float64(srcH))
	if scale > 1.0 {
		scale = 1.0 // avoid pixelation upscaling beyond source resolution
	}

	newW := max(1, int(float64(srcW)*scale))
	newH := max(1, int(float64(srcH)*scale))

	scaled := image.NewRGBA(image.Rect(0, 0, newW, newH))
	if newW == srcW && newH == srcH {
		draw.Draw(scaled, scaled.Bounds(), img, bounds.Min, draw.Src)
	} else {
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, bounds, draw.Src, nil)
	}

	// Make height an exact multiple of 6 so Sixel bands align cleanly;
	// any extra padding rows remain transparent (Alpha=0) so no extra strip is drawn.
	paddedH := newH
	if rem := paddedH % 6; rem != 0 {
		paddedH += (6 - rem)
	}

	bgCol := parseHex(bgHex)
	dst := image.NewRGBA(image.Rect(0, 0, newW, paddedH))

	// Convert semi-transparent anti-aliased edge pixels using matte pre-blending against bgCol
	// while keeping background pixels (alpha < 28) strictly transparent (RGBA{0,0,0,0}).
	// Because P2=1 is used, skipped transparent pixels preserve the underlying slide cell
	// background (including diagonal two-tone themes), and matte blending prevents dark fringes.
	for y := 0; y < newH; y++ {
		for x := 0; x < newW; x++ {
			c := scaled.RGBAAt(x, y)
			if c.A < 28 {
				dst.SetRGBA(x, y, color.RGBA{})
			} else if c.A == 255 {
				dst.SetRGBA(x, y, c)
			} else {
				br, bg, bb := blendAlpha(c, bgCol)
				dst.SetRGBA(x, y, color.RGBA{R: br, G: bg, B: bb, A: 255})
			}
		}
	}

	if out := encodeSixelTransparent(dst); out != "" {
		return out
	}
	return r.renderHalfBlock(img, maxCellsW, maxCellsH, bgHex)
}

func (r *ImageRenderer) renderPlaceholder(path string, w, h int, errMsg string) string {
	var sb strings.Builder
	title := fmt.Sprintf("[ Image: %s ]", filepath.Base(path))
	if len(title) > w {
		title = title[:w]
	}
	for i := 0; i < h; i++ {
		if i == h/2 {
			pad := (w - len(title)) / 2
			if pad < 0 {
				pad = 0
			}
			sb.WriteString(strings.Repeat(" ", pad) + title)
		} else {
			sb.WriteString(strings.Repeat("·", w))
		}
		if i+1 < h {
			sb.WriteString("\n")
		}
	}
	return sb.String()
}

func parseHex(hexStr string) color.RGBA {
	hexStr = strings.TrimPrefix(hexStr, "#")
	if len(hexStr) == 6 {
		var r, g, b uint8
		fmt.Sscanf(hexStr, "%02x%02x%02x", &r, &g, &b)
		return color.RGBA{R: r, G: g, B: b, A: 255}
	}
	return color.RGBA{R: 0, G: 0, B: 0, A: 255}
}

func blendAlpha(src color.Color, bg color.RGBA) (uint8, uint8, uint8) {
	r, g, b, a := src.RGBA()
	if a == 0 {
		return bg.R, bg.G, bg.B
	}
	if a >= 0xffff {
		return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
	}
	alpha := float64(a) / 65535.0
	invAlpha := 1.0 - alpha
	// Handle un-premultiplied color.RGBA struct literals (where channel > alpha) gracefully,
	// while using exact Porter-Duff premultiplied composition for standard Go images.
	if r > a || g > a || b > a {
		outR := float64(r>>8)*alpha + float64(bg.R)*invAlpha
		outG := float64(g>>8)*alpha + float64(bg.G)*invAlpha
		outB := float64(b>>8)*alpha + float64(bg.B)*invAlpha
		return uint8(outR + 0.5), uint8(outG + 0.5), uint8(outB + 0.5)
	}
	outR := min(255.0, float64(r)/257.0+float64(bg.R)*invAlpha)
	outG := min(255.0, float64(g)/257.0+float64(bg.G)*invAlpha)
	outB := min(255.0, float64(b)/257.0+float64(bg.B)*invAlpha)
	return uint8(outR + 0.5), uint8(outG + 0.5), uint8(outB + 0.5)
}
