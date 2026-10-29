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
	ProtocolAuto      Protocol = "auto"
)

// DetectProtocol detects the best supported protocol from environment variables.
func DetectProtocol() Protocol {
	if os.Getenv("KITTY_WINDOW_ID") != "" || os.Getenv("KITTY_PID") != "" {
		return ProtocolKitty
	}
	termProg := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	if termProg == "iterm.app" || termProg == "wezterm" {
		return ProtocolITerm2
	}
	// For cross-platform stability (especially Windows Terminal, VSCode terminal, Alacritty, tmux),
	// HalfBlock truecolor is the default and provides perfect Lip Gloss layout composition.
	return ProtocolHalfBlock
}

// ImageRenderer handles loading, resizing, and rendering images for the terminal.
type ImageRenderer struct {
	baseDir  string
	protocol Protocol
	cache    map[string]string
	imgCache map[string]image.Image
	mu       sync.RWMutex
	client   *http.Client
}

// NewImageRenderer creates a new ImageRenderer.
func NewImageRenderer(baseDir string, proto Protocol) *ImageRenderer {
	if proto == ProtocolAuto || proto == "" {
		proto = DetectProtocol()
	}
	return &ImageRenderer{
		baseDir:  baseDir,
		protocol: proto,
		cache:    make(map[string]string),
		imgCache: make(map[string]image.Image),
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

// SetProtocol changes the current rendering protocol.
func (r *ImageRenderer) SetProtocol(proto Protocol) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.protocol = proto
	r.cache = make(map[string]string) // clear cached strings
}

// GetProtocol returns the current rendering protocol.
func (r *ImageRenderer) GetProtocol() Protocol {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.protocol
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

	var rendered string
	switch proto {
	case ProtocolKitty:
		rendered = r.renderKitty(img, maxCellsW, maxCellsH)
	case ProtocolITerm2:
		rendered = r.renderITerm2(img, maxCellsW, maxCellsH)
	case ProtocolSixel:
		rendered = r.renderSixel(img, maxCellsW, maxCellsH, bgHex)
	default: // ProtocolHalfBlock
		rendered = r.renderHalfBlock(img, maxCellsW, maxCellsH, bgHex)
	}

	r.mu.Lock()
	r.cache[cacheKey] = rendered
	r.mu.Unlock()

	return rendered, nil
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
	case ProtocolKitty:
		rendered = r.renderKitty(img, targetCellsW, targetCellsH)
	case ProtocolITerm2:
		rendered = r.renderITerm2(img, targetCellsW, targetCellsH)
	case ProtocolSixel:
		rendered = r.renderSixel(img, targetCellsW, targetCellsH, bgHex)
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

func (r *ImageRenderer) renderKitty(img image.Image, maxCellsW, maxCellsH int) string {
	// Encode to PNG in memory
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return r.renderHalfBlock(img, maxCellsW, maxCellsH, "#000000")
	}

	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())
	// Chunk into 4096-byte slices according to Kitty protocol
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
			sb.WriteString(fmt.Sprintf("\x1b_Ga=T,f=100,c=%d,r=%d,m=%d;%s\x1b\\", maxCellsW, maxCellsH, m, chunk))
		} else {
			sb.WriteString(fmt.Sprintf("\x1b_Gm=%d;%s\x1b\\", m, chunk))
		}
	}
	return sb.String()
}

func (r *ImageRenderer) renderITerm2(img image.Image, maxCellsW, maxCellsH int) string {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return r.renderHalfBlock(img, maxCellsW, maxCellsH, "#000000")
	}
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())
	return fmt.Sprintf("\x1b]1337;File=inline=1;width=%d;height=%d:%s\a", maxCellsW, maxCellsH, encoded)
}

func (r *ImageRenderer) renderSixel(img image.Image, maxCellsW, maxCellsH int, bgHex string) string {
	// Sixel encoding fallback to high-quality HalfBlock for consistent truecolor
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
	r, g, b, a := src.RGBA() // 0-65535
	alpha := float64(a) / 65535.0
	bgR := float64(bg.R)
	bgG := float64(bg.G)
	bgB := float64(bg.B)

	outR := uint8(float64(r>>8)*alpha + bgR*(1.0-alpha))
	outG := uint8(float64(g>>8)*alpha + bgG*(1.0-alpha))
	outB := uint8(float64(b>>8)*alpha + bgB*(1.0-alpha))
	return outR, outG, outB
}
