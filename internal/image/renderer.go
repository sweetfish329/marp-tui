package image

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/iterm2"
	"github.com/charmbracelet/x/ansi/kitty"
	"golang.org/x/image/draw"
)

// Protocol represents the terminal graphics protocol to use.
type Protocol string

const (
	ProtocolHalfBlock Protocol = "halfblock"
	ProtocolKitty     Protocol = "kitty"
	ProtocolITerm2    Protocol = "iterm2"
	ProtocolSixel     Protocol = "sixel"

	defaultCellPxW = 10
	defaultCellPxH = 20
	maxPixelWidth  = 3840
	maxPixelHeight = 2160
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

// OverlayFadeAlphas defines the intermediate opacity steps painted before the final 100% overlay frame.
var OverlayFadeAlphas = []float64{0.16, 0.40, 0.65, 0.85}

const maxOverlayFadeCacheEntries = 256

type overlaySource struct {
	img       image.Image
	maxCellsW int
	maxCellsH int
	bgHex     string
	proto     Protocol
}

// ImageRenderer handles loading, resizing, and rendering images for the terminal.
type ImageRenderer struct {
	baseDir          string
	protocol         Protocol
	autoMode         bool
	cellPxW          int
	cellPxH          int
	cache            map[string]string
	imgCache         map[string]image.Image
	overlaySources   map[[32]byte]overlaySource
	overlayFadeCache map[[32]byte][]string
	mu               sync.RWMutex
	client           *http.Client
}

func newImageRenderer(baseDir string, proto Protocol, autoMode bool) *ImageRenderer {
	return &ImageRenderer{
		baseDir:          baseDir,
		protocol:         proto,
		autoMode:         autoMode,
		cellPxW:          defaultCellPxW,
		cellPxH:          defaultCellPxH,
		cache:            make(map[string]string),
		imgCache:         make(map[string]image.Image),
		overlaySources:   make(map[[32]byte]overlaySource),
		overlayFadeCache: make(map[[32]byte][]string),
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

// NewImageRenderer creates a new ImageRenderer using automatic terminal protocol detection.
func NewImageRenderer(baseDir string) *ImageRenderer {
	return newImageRenderer(baseDir, DetectProtocol(), true)
}

// NewImageRendererWithProtocol creates an ImageRenderer pinned to a specific protocol.
func NewImageRendererWithProtocol(baseDir string, proto Protocol) *ImageRenderer {
	return newImageRenderer(baseDir, proto, false)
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
	r.overlaySources = make(map[[32]byte]overlaySource)
	r.overlayFadeCache = make(map[[32]byte][]string)
	return true
}

// SetProtocolMode updates the rendering protocol mode at runtime ("auto", "sixel", "kitty", "iterm2", "halfblock").
// Returns true if the effective protocol changed and caches were invalidated.
func (r *ImageRenderer) SetProtocolMode(mode string) bool {
	var nextProto Protocol
	var nextAuto bool
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case string(ProtocolSixel):
		nextProto = ProtocolSixel
	case string(ProtocolKitty):
		nextProto = ProtocolKitty
	case string(ProtocolITerm2):
		nextProto = ProtocolITerm2
	case string(ProtocolHalfBlock):
		nextProto = ProtocolHalfBlock
	default:
		nextProto = DetectProtocol()
		nextAuto = true
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	changed := r.protocol != nextProto || r.autoMode != nextAuto
	r.protocol = nextProto
	r.autoMode = nextAuto
	if changed {
		r.cache = make(map[string]string)
		r.overlaySources = make(map[[32]byte]overlaySource)
		r.overlayFadeCache = make(map[[32]byte][]string)
	}
	return changed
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
	r.overlaySources = make(map[[32]byte]overlaySource)
	r.overlayFadeCache = make(map[[32]byte][]string)
	return true
}

// GetCellSize returns the pixel width and height of a single terminal character cell.
func (r *ImageRenderer) GetCellSize() (int, int) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.cellPxW <= 0 || r.cellPxH <= 0 {
		return defaultCellPxW, defaultCellPxH
	}
	return r.cellPxW, r.cellPxH
}

// ImageFilter configures optional Marp CSS-like image filters.
// Zero values for Opacity, Brightness, Contrast, and Saturate are treated as identity (1.0).
type ImageFilter struct {
	Opacity    float64
	Brightness float64
	Blur       float64
	Contrast   float64
	Grayscale  float64
	Sepia      float64
	Invert     float64
	Saturate   float64
	HueRotate  float64
}

func (f ImageFilter) normalized() ImageFilter {
	out := f
	if out.Opacity <= 0 {
		out.Opacity = 1.0
	} else if out.Opacity > 1.0 {
		out.Opacity = 1.0
	}
	if out.Brightness <= 0 {
		out.Brightness = 1.0
	} else if out.Brightness > 3.0 {
		out.Brightness = 3.0
	}
	if out.Blur < 0 {
		out.Blur = 0
	} else if out.Blur > 20.0 {
		out.Blur = 20.0
	}
	if out.Contrast <= 0 {
		out.Contrast = 1.0
	} else if out.Contrast > 3.0 {
		out.Contrast = 3.0
	}
	if out.Grayscale < 0 {
		out.Grayscale = 0
	} else if out.Grayscale > 1.0 {
		out.Grayscale = 1.0
	}
	if out.Sepia < 0 {
		out.Sepia = 0
	} else if out.Sepia > 1.0 {
		out.Sepia = 1.0
	}
	if out.Invert < 0 {
		out.Invert = 0
	} else if out.Invert > 1.0 {
		out.Invert = 1.0
	}
	if out.Saturate <= 0 {
		out.Saturate = 1.0
	} else if out.Saturate > 3.0 {
		out.Saturate = 3.0
	}
	out.HueRotate = math.Mod(out.HueRotate, 360.0)
	return out
}

// HasFilter reports whether any visual filter effect is active.
func (f ImageFilter) HasFilter() bool {
	n := f.normalized()
	return n.Blur > 0.01 ||
		n.Opacity < 0.999 ||
		math.Abs(n.Brightness-1.0) > 0.001 ||
		math.Abs(n.Contrast-1.0) > 0.001 ||
		n.Grayscale > 0.001 ||
		n.Sepia > 0.001 ||
		n.Invert > 0.001 ||
		math.Abs(n.Saturate-1.0) > 0.001 ||
		math.Abs(n.HueRotate) > 0.1
}

// CacheKey returns a stable key segment representing the filter parameters.
func (f ImageFilter) CacheKey() string {
	if !f.HasFilter() {
		return ""
	}
	n := f.normalized()
	return fmt.Sprintf(":f(o=%.2f,b=%.2f,r=%.1f,c=%.2f,g=%.2f,sp=%.2f,iv=%.2f,sa=%.2f,h=%.1f)",
		n.Opacity, n.Brightness, n.Blur, n.Contrast, n.Grayscale, n.Sepia, n.Invert, n.Saturate, n.HueRotate)
}

// ClearCache invalidates both decoded source images and rendered terminal sequences,
// allowing modified local image files to be picked up on live reload.
func (r *ImageRenderer) ClearCache() {
	r.mu.Lock()
	r.cache = make(map[string]string)
	r.imgCache = make(map[string]image.Image)
	r.overlaySources = make(map[[32]byte]overlaySource)
	r.overlayFadeCache = make(map[[32]byte][]string)
	r.mu.Unlock()
}

// Render renders an image to fit within width and height cells.
// bgColor is used for alpha blending in HalfBlock mode.
func (r *ImageRenderer) Render(imgURL string, maxCellsW, maxCellsH int, bgHex string) (string, error) {
	return r.RenderWithFilter(imgURL, maxCellsW, maxCellsH, bgHex, ImageFilter{})
}

// RenderWithFilter renders an image to fit within width and height cells while preserving its aspect ratio,
// with optional Marp filters applied.
func (r *ImageRenderer) RenderWithFilter(imgURL string, maxCellsW, maxCellsH int, bgHex string, filter ImageFilter) (string, error) {
	rendered, _, _, err := r.RenderFittedWithFilter(imgURL, maxCellsW, maxCellsH, bgHex, filter)
	return rendered, err
}

// fitImageCells calculates the exact terminal cell dimensions (usedW, usedH) that fit
// an image of size (srcW, srcH) inside (maxCellsW, maxCellsH) while preserving its aspect ratio.
func (r *ImageRenderer) fitImageCells(srcW, srcH, maxCellsW, maxCellsH int, proto Protocol) (int, int) {
	return r.fitImageCellsWithOptions(srcW, srcH, maxCellsW, maxCellsH, proto, false)
}

func (r *ImageRenderer) fitImageCellsWithOptions(srcW, srcH, maxCellsW, maxCellsH int, proto Protocol, allowUpscale bool) (int, int) {
	if srcW <= 0 || srcH <= 0 || maxCellsW <= 0 || maxCellsH <= 0 {
		return max(1, maxCellsW), max(1, maxCellsH)
	}

	if proto == ProtocolHalfBlock {
		// Half-block renders 1x2 virtual pixels per terminal cell.
		scale := min(float64(maxCellsW)/float64(srcW), float64(maxCellsH*2)/float64(srcH))
		newW := max(1, int(math.Round(float64(srcW)*scale)))
		newH := max(1, int(math.Round(float64(srcH)*scale)))
		if newH%2 != 0 {
			newH++
		}
		usedW := min(maxCellsW, newW)
		usedH := min(maxCellsH, max(1, newH/2))
		return usedW, usedH
	}

	cellPxW, cellPxH := r.GetCellSize()
	maxPxW := maxCellsW * cellPxW
	maxPxH := maxCellsH * cellPxH
	scale := min(float64(maxPxW)/float64(srcW), float64(maxPxH)/float64(srcH))
	if !allowUpscale && scale > 1.0 {
		scale = 1.0 // avoid blurry upscaling beyond native image resolution
	}
	drawW := max(1.0, float64(srcW)*scale)
	drawH := max(1.0, float64(srcH)*scale)
	usedW := min(maxCellsW, max(1, int(math.Round(drawW/float64(cellPxW)))))
	usedH := min(maxCellsH, max(1, int(math.Round(drawH/float64(cellPxH)))))
	return usedW, usedH
}

// MeasureFittedCells returns the exact occupied terminal cell dimensions (usedW, usedH)
// that RenderFittedWithFilter will occupy for imgURL inside maxCellsW x maxCellsH,
// without encoding any terminal graphics sequences.
func (r *ImageRenderer) MeasureFittedCells(imgURL string, maxCellsW, maxCellsH int) (int, int, error) {
	if maxCellsW <= 0 || maxCellsH <= 0 {
		return 0, 0, nil
	}
	img, err := r.loadImage(imgURL)
	if err != nil {
		return maxCellsW, maxCellsH, err
	}
	proto := r.GetProtocol()
	bounds := img.Bounds()
	usedW, usedH := r.fitImageCells(bounds.Dx(), bounds.Dy(), maxCellsW, maxCellsH, proto)
	return usedW, usedH, nil
}

// RenderFitted renders an image preserving its aspect ratio inside maxCellsW x maxCellsH,
// returning the rendered escape sequence along with the exact occupied cell width and height.
func (r *ImageRenderer) RenderFitted(imgURL string, maxCellsW, maxCellsH int, bgHex string) (string, int, int, error) {
	return r.RenderFittedWithFilter(imgURL, maxCellsW, maxCellsH, bgHex, ImageFilter{})
}

// RenderFittedWithFilter renders an image preserving its aspect ratio with optional Marp filters,
// returning the rendered escape sequence along with the exact occupied cell width and height.
func (r *ImageRenderer) RenderFittedWithFilter(imgURL string, maxCellsW, maxCellsH int, bgHex string, filter ImageFilter) (string, int, int, error) {
	return r.renderFittedInternal(imgURL, maxCellsW, maxCellsH, bgHex, filter, false)
}

// RenderContainWithFilter renders an image in CSS `contain` mode (`![bg ... fit]`):
// preserving exact aspect ratio while scaling up or down to fit cleanly inside maxCellsW x maxCellsH,
// returning the rendered sequence and its exact occupied cell width and height.
func (r *ImageRenderer) RenderContainWithFilter(imgURL string, maxCellsW, maxCellsH int, bgHex string, filter ImageFilter) (string, int, int, error) {
	return r.renderFittedInternal(imgURL, maxCellsW, maxCellsH, bgHex, filter, true)
}

func (r *ImageRenderer) renderFittedInternal(imgURL string, maxCellsW, maxCellsH int, bgHex string, filter ImageFilter, allowUpscale bool) (string, int, int, error) {
	if maxCellsW <= 0 || maxCellsH <= 0 {
		return "", 0, 0, nil
	}

	img, err := r.loadImage(imgURL)
	if err != nil {
		placeholder := r.renderPlaceholder(imgURL, maxCellsW, maxCellsH, err.Error())
		return placeholder, maxCellsW, maxCellsH, err
	}

	proto := r.GetProtocol()
	bounds := img.Bounds()
	usedW, usedH := r.fitImageCellsWithOptions(bounds.Dx(), bounds.Dy(), maxCellsW, maxCellsH, proto, allowUpscale)

	cellPxW, cellPxH := r.GetCellSize()
	modeKey := "fit"
	if allowUpscale {
		modeKey = "contain"
	}
	cacheKey := fmt.Sprintf("%s:%s:%d:%d:%d:%d:%s:%s%s", modeKey, imgURL, usedW, usedH, cellPxW, cellPxH, bgHex, proto, filter.CacheKey())
	r.mu.RLock()
	if cached, ok := r.cache[cacheKey]; ok {
		r.mu.RUnlock()
		return cached, usedW, usedH, nil
	}
	r.mu.RUnlock()

	workImg := img
	if allowUpscale && proto == ProtocolSixel {
		// renderSixel clamps scale <= 1.0, so upscale small source images to contain target pixels
		// while preserving exact aspect ratio.
		srcW, srcH := bounds.Dx(), bounds.Dy()
		targetW := min(maxPixelWidth, max(1, usedW*cellPxW))
		targetH := min(maxPixelHeight, max(6, ((usedH*cellPxH)/6)*6))
		if srcW > 0 && srcH > 0 && (srcW < targetW && srcH < targetH) {
			scale := min(float64(targetW)/float64(srcW), float64(targetH)/float64(srcH))
			newW := max(1, int(math.Round(float64(srcW)*scale)))
			newH := max(1, int(math.Round(float64(srcH)*scale)))
			scaled := image.NewRGBA(image.Rect(0, 0, newW, newH))
			draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, bounds, draw.Src, nil)
			workImg = scaled
		}
	}

	if filter.HasFilter() {
		workImg = ApplyFilter(workImg, filter, bgHex)
	}

	rendered := r.renderByProtocol(workImg, usedW, usedH, bgHex, proto)

	r.mu.Lock()
	r.cache[cacheKey] = rendered
	r.mu.Unlock()

	return rendered, usedW, usedH, nil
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

func (r *ImageRenderer) encodeByProtocol(img image.Image, maxCellsW, maxCellsH int, bgHex string, proto Protocol) string {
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

func (r *ImageRenderer) renderByProtocol(img image.Image, maxCellsW, maxCellsH int, bgHex string, proto Protocol) string {
	rendered := r.encodeByProtocol(img, maxCellsW, maxCellsH, bgHex, proto)
	if rendered != "" && (proto == ProtocolKitty || proto == ProtocolITerm2 || proto == ProtocolSixel) {
		r.registerOverlaySource(rendered, img, maxCellsW, maxCellsH, bgHex, proto)
	}
	return rendered
}

func (r *ImageRenderer) registerOverlaySource(rendered string, img image.Image, maxCellsW, maxCellsH int, bgHex string, proto Protocol) {
	if img == nil || rendered == "" {
		return
	}
	// Store a size-bounded image copy so subsequent fade-in frame generation stays fast and lightweight.
	cellW, cellH := r.GetCellSize()
	boundW := min(maxPixelWidth, max(1, maxCellsW*cellW))
	boundH := min(maxPixelHeight, max(1, maxCellsH*cellH))
	if proto != ProtocolSixel {
		boundW = min(maxPixelWidth, boundW*2)
		boundH = min(maxPixelHeight, boundH*2)
	}
	storedImg := r.scaleDownIfNeeded(img, boundW, boundH)
	key := sha256.Sum256([]byte(rendered))

	r.mu.Lock()
	if len(r.overlaySources) >= maxOverlayFadeCacheEntries {
		r.overlaySources = make(map[[32]byte]overlaySource)
		r.overlayFadeCache = make(map[[32]byte][]string)
	}
	r.overlaySources[key] = overlaySource{
		img:       storedImg,
		maxCellsW: maxCellsW,
		maxCellsH: maxCellsH,
		bgHex:     bgHex,
		proto:     proto,
	}
	r.mu.Unlock()
}

// BuildOverlayFadeSeqs returns cached intermediate fade-in graphic sequences (one per OverlayFadeAlphas entry)
// for a rendered pixel-layer overlay sequence. Returns nil if the sequence has no recorded source.
func (r *ImageRenderer) BuildOverlayFadeSeqs(finalSeq string) []string {
	if r == nil || finalSeq == "" {
		return nil
	}
	key := sha256.Sum256([]byte(finalSeq))

	r.mu.RLock()
	if cached, ok := r.overlayFadeCache[key]; ok {
		r.mu.RUnlock()
		return cached
	}
	src, hasSrc := r.overlaySources[key]
	r.mu.RUnlock()

	if !hasSrc || src.img == nil {
		return nil
	}

	frames := make([]string, len(OverlayFadeAlphas))
	for i, alpha := range OverlayFadeAlphas {
		faded := fadeOverlayImage(src.img, alpha, src.bgHex, src.proto)
		frames[i] = r.encodeByProtocol(faded, src.maxCellsW, src.maxCellsH, src.bgHex, src.proto)
	}

	r.mu.Lock()
	if len(r.overlayFadeCache) >= maxOverlayFadeCacheEntries {
		r.overlayFadeCache = make(map[[32]byte][]string)
	}
	r.overlayFadeCache[key] = frames
	r.mu.Unlock()

	return frames
}

// PrewarmOverlayFade eagerly generates and caches fade-in frames for a rendered overlay sequence.
func (r *ImageRenderer) PrewarmOverlayFade(finalSeq string) {
	_ = r.BuildOverlayFadeSeqs(finalSeq)
}

// fadeOverlayImage produces an intermediate fade-in image at opacity alpha (0..1):
//   - Sixel / iTerm2: keeps transparent pixels (A < 28) untouched and blends visible pixels
//     linearly from bgHex toward their final anti-aliased color (identical pixel mask, clean overwrite).
//   - Kitty: scales premultiplied RGBA alpha directly for true PNG alpha fade-in (Kitty clears prior frame atomically).
func fadeOverlayImage(src image.Image, alpha float64, bgHex string, proto Protocol) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}
	alpha = min(1.0, max(0.0, alpha))

	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(rgba, rgba.Bounds(), src, b.Min, draw.Src)
	pix := rgba.Pix

	if proto == ProtocolSixel || proto == ProtocolITerm2 {
		bgCol := parseHex(bgHex)
		bgR, bgG, bgB := float64(bgCol.R), float64(bgCol.G), float64(bgCol.B)
		invA := 1.0 - alpha
		for i := 0; i < len(pix); i += 4 {
			a := pix[i+3]
			if a < 28 {
				pix[i], pix[i+1], pix[i+2], pix[i+3] = 0, 0, 0, 0
				continue
			}
			c := color.RGBA{R: pix[i], G: pix[i+1], B: pix[i+2], A: a}
			fr, fg, fb := blendAlpha(c, bgCol)
			pix[i] = uint8(min(255.0, max(0.0, float64(fr)*alpha+bgR*invA+0.5)))
			pix[i+1] = uint8(min(255.0, max(0.0, float64(fg)*alpha+bgG*invA+0.5)))
			pix[i+2] = uint8(min(255.0, max(0.0, float64(fb)*alpha+bgB*invA+0.5)))
			pix[i+3] = 255
		}
		return rgba
	}

	// Kitty / iTerm2: premultiplied RGBA alpha scaling for native PNG alpha fade-in
	for i := 0; i < len(pix); i += 4 {
		if pix[i+3] == 0 {
			continue
		}
		pix[i] = uint8(min(255.0, max(0.0, float64(pix[i])*alpha+0.5)))
		pix[i+1] = uint8(min(255.0, max(0.0, float64(pix[i+1])*alpha+0.5)))
		pix[i+2] = uint8(min(255.0, max(0.0, float64(pix[i+2])*alpha+0.5)))
		pix[i+3] = uint8(min(255.0, max(0.0, float64(pix[i+3])*alpha+0.5)))
	}
	return rgba
}

// RenderCover renders an image cropped to completely fill the target area (Cover mode).
func (r *ImageRenderer) RenderCover(imgURL string, targetCellsW, targetCellsH int, bgHex string) (string, error) {
	return r.RenderCoverWithFilter(imgURL, targetCellsW, targetCellsH, bgHex, ImageFilter{})
}

// RenderCoverWithFilter renders an image in Cover mode with optional Marp filters applied.
func (r *ImageRenderer) RenderCoverWithFilter(imgURL string, targetCellsW, targetCellsH int, bgHex string, filter ImageFilter) (string, error) {
	if targetCellsW <= 0 || targetCellsH <= 0 {
		return "", nil
	}

	r.mu.RLock()
	proto := r.protocol
	cacheKey := fmt.Sprintf("cover:%s:%d:%d:%s:%s%s", imgURL, targetCellsW, targetCellsH, bgHex, proto, filter.CacheKey())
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
		targetW := min(maxPixelWidth, max(1, targetCellsW*cellW))
		targetH := min(maxPixelHeight, max(1, targetCellsH*cellH))
		cropped := cropToAspect(img, targetW, targetH)
		// Scale to exact target pixel dimensions so low-res cover images (e.g. ![bg right:40%])
		// fill the entire split pane cleanly without shrinking into a small corner under Sixel.
		cb := cropped.Bounds()
		if cb.Dx() != targetW || cb.Dy() != targetH {
			filled := image.NewRGBA(image.Rect(0, 0, targetW, targetH))
			draw.CatmullRom.Scale(filled, filled.Bounds(), cropped, cb, draw.Src, nil)
			cropped = filled
		}
		if filter.HasFilter() {
			cropped = ApplyFilter(cropped, filter, bgHex)
		}
		rendered = r.renderByProtocol(cropped, targetCellsW, targetCellsH, bgHex, proto)
	default:
		if filter.HasFilter() {
			img = ApplyFilter(img, filter, bgHex)
		}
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

	return encodeHalfBlock(scaled, cropX, cropY, targetW, targetH, bgCol)
}

func encodeHalfBlock(img *image.RGBA, cropX, cropY, targetW, targetH int, bgCol color.RGBA) string {
	var sb strings.Builder
	for y := 0; y < targetH; y += 2 {
		for x := 0; x < targetW; x++ {
			cTop := img.At(cropX+x, cropY+y)
			cBottom := img.At(cropX+x, cropY+y+1)

			topR, topG, topB := blendAlpha(cTop, bgCol)
			botR, botG, botB := blendAlpha(cBottom, bgCol)

			// ▀ has foreground for top half, background for bottom half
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

	return encodeHalfBlock(dst, 0, 0, newW, newH, bgCol)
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

func (r *ImageRenderer) prepareOverlayImage(img image.Image, maxCellsW, maxCellsH int) image.Image {
	cellPxW, cellPxH := r.GetCellSize()
	// Downscale oversized photos while keeping 1:1 vector heading images untouched
	return r.scaleDownIfNeeded(img, min(maxPixelWidth, maxCellsW*cellPxW*2), min(maxPixelHeight, maxCellsH*cellPxH*2))
}

func (r *ImageRenderer) renderKitty(img image.Image, maxCellsW, maxCellsH int) string {
	prepared := r.prepareOverlayImage(img, maxCellsW, maxCellsH)
	var buf bytes.Buffer
	err := kitty.EncodeGraphics(&buf, prepared, &kitty.Options{
		Action:          kitty.TransmitAndPut,
		Transmission:    kitty.Direct,
		Quiet:           2,
		DoNotMoveCursor: true,
		Format:          kitty.PNG,
		Columns:         maxCellsW,
		Rows:            maxCellsH,
		Chunk:           true,
	})
	if err != nil {
		return r.renderHalfBlock(img, maxCellsW, maxCellsH, "#000000")
	}
	return buf.String()
}

func (r *ImageRenderer) renderITerm2(img image.Image, maxCellsW, maxCellsH int) string {
	prepared := r.prepareOverlayImage(img, maxCellsW, maxCellsH)
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, prepared); err != nil {
		return r.renderHalfBlock(img, maxCellsW, maxCellsH, "#000000")
	}
	encoded := make([]byte, base64.StdEncoding.EncodedLen(pngBuf.Len()))
	base64.StdEncoding.Encode(encoded, pngBuf.Bytes())

	return ansi.ITerm2(iterm2.File{
		Inline:          true,
		Width:           iterm2.Cells(maxCellsW),
		Height:          iterm2.Cells(maxCellsH),
		DoNotMoveCursor: true,
		Content:         encoded,
	})
}

func (r *ImageRenderer) renderSixel(img image.Image, maxCellsW, maxCellsH int, bgHex string) string {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW == 0 || srcH == 0 || maxCellsW <= 0 || maxCellsH <= 0 {
		return ""
	}

	cellPxW, cellPxH := r.GetCellSize()
	targetW := min(maxPixelWidth, maxCellsW*cellPxW)
	rawTargetH := min(maxPixelHeight, maxCellsH*cellPxH)
	// Clamp Sixel height to the largest multiple of 6 that fits within maxCellsH rows
	// so 6px band padding never overflows into the next row (e.g. heading underline or slide border).
	targetH := max(6, (rawTargetH/6)*6)

	scale := min(float64(targetW)/float64(srcW), float64(targetH)/float64(srcH))
	if scale > 1.0 {
		scale = 1.0 // avoid pixelation upscaling beyond source resolution
	}

	newW := max(1, int(float64(srcW)*scale))
	newH := min(targetH, max(1, int(float64(srcH)*scale)))

	scaled := image.NewRGBA(image.Rect(0, 0, newW, newH))
	if newW == srcW && newH == srcH {
		draw.Draw(scaled, scaled.Bounds(), img, bounds.Min, draw.Src)
	} else {
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), img, bounds, draw.Src, nil)
	}

	// Make height an exact multiple of 6 without exceeding targetH;
	// any extra padding rows remain transparent (Alpha=0) so no extra strip is drawn.
	paddedH := newH
	if rem := paddedH % 6; rem != 0 {
		paddedH += (6 - rem)
	}
	if paddedH > targetH {
		paddedH = targetH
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

// ApplyFilter applies Marp CSS-like filters (blur, grayscale, sepia, saturate, hue-rotate,
// invert, contrast, brightness, and opacity blending against bgHex) to an image.
func ApplyFilter(src image.Image, filter ImageFilter, bgHex string) image.Image {
	if src == nil || !filter.HasFilter() {
		return src
	}
	f := filter.normalized()
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return src
	}

	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(rgba, rgba.Bounds(), src, b.Min, draw.Src)

	if radius := int(math.Round(f.Blur)); radius > 0 {
		rgba = boxBlurRGBA(rgba, radius)
	}

	bgCol := parseHex(bgHex)
	hasGray := f.Grayscale > 0.001
	hasSepia := f.Sepia > 0.001
	hasSat := math.Abs(f.Saturate-1.0) > 0.001
	hasHue := math.Abs(f.HueRotate) > 0.1
	hasInvert := f.Invert > 0.001
	hasContrast := math.Abs(f.Contrast-1.0) > 0.001
	hasBright := math.Abs(f.Brightness-1.0) > 0.001
	hasOpacity := f.Opacity < 0.999

	if hasGray || hasSepia || hasSat || hasHue || hasInvert || hasContrast || hasBright || hasOpacity {
		invOp := 1.0 - f.Opacity
		bgR, bgG, bgB := float64(bgCol.R), float64(bgCol.G), float64(bgCol.B)

		// Precompute CSS hue-rotate 3x3 matrix if active
		var h00, h01, h02, h10, h11, h12, h20, h21, h22 float64
		if hasHue {
			rad := f.HueRotate * math.Pi / 180.0
			cosA := math.Cos(rad)
			sinA := math.Sin(rad)
			h00 = 0.213 + cosA*0.787 - sinA*0.213
			h01 = 0.715 - cosA*0.715 - sinA*0.715
			h02 = 0.072 - cosA*0.072 + sinA*0.928
			h10 = 0.213 - cosA*0.213 + sinA*0.143
			h11 = 0.715 + cosA*0.285 + sinA*0.140
			h12 = 0.072 - cosA*0.072 - sinA*0.283
			h20 = 0.213 - cosA*0.213 - sinA*0.787
			h21 = 0.715 - cosA*0.715 + sinA*0.715
			h22 = 0.072 + cosA*0.928 + sinA*0.072
		}

		pix := rgba.Pix
		for i := 0; i < len(pix); i += 4 {
			if pix[i+3] == 0 {
				continue
			}
			r := float64(pix[i])
			g := float64(pix[i+1])
			bl := float64(pix[i+2])

			if hasGray {
				lum := 0.2126*r + 0.7152*g + 0.0722*bl
				invG := 1.0 - f.Grayscale
				r = r*invG + lum*f.Grayscale
				g = g*invG + lum*f.Grayscale
				bl = bl*invG + lum*f.Grayscale
			}
			if hasSepia {
				sr := min(255.0, 0.393*r+0.769*g+0.189*bl)
				sg := min(255.0, 0.349*r+0.686*g+0.168*bl)
				sb := min(255.0, 0.272*r+0.534*g+0.131*bl)
				invS := 1.0 - f.Sepia
				r = r*invS + sr*f.Sepia
				g = g*invS + sg*f.Sepia
				bl = bl*invS + sb*f.Sepia
			}
			if hasSat {
				lum := 0.2126*r + 0.7152*g + 0.0722*bl
				r = lum + (r-lum)*f.Saturate
				g = lum + (g-lum)*f.Saturate
				bl = lum + (bl-lum)*f.Saturate
			}
			if hasHue {
				nr := h00*r + h01*g + h02*bl
				ng := h10*r + h11*g + h12*bl
				nb := h20*r + h21*g + h22*bl
				r, g, bl = nr, ng, nb
			}
			if hasInvert {
				invI := 1.0 - f.Invert
				r = r*invI + (255.0-r)*f.Invert
				g = g*invI + (255.0-g)*f.Invert
				bl = bl*invI + (255.0-bl)*f.Invert
			}
			if hasContrast {
				r = (r-127.5)*f.Contrast + 127.5
				g = (g-127.5)*f.Contrast + 127.5
				bl = (bl-127.5)*f.Contrast + 127.5
			}
			if hasBright {
				r = r * f.Brightness
				g = g * f.Brightness
				bl = bl * f.Brightness
			}
			r = min(255.0, max(0.0, r))
			g = min(255.0, max(0.0, g))
			bl = min(255.0, max(0.0, bl))
			if hasOpacity {
				r = r*f.Opacity + bgR*invOp
				g = g*f.Opacity + bgG*invOp
				bl = bl*f.Opacity + bgB*invOp
			}
			pix[i] = uint8(min(255.0, max(0.0, r+0.5)))
			pix[i+1] = uint8(min(255.0, max(0.0, g+0.5)))
			pix[i+2] = uint8(min(255.0, max(0.0, bl+0.5)))
		}
	}

	return rgba
}

// boxBlurRGBA performs a fast O(W*H) separable 2-pass box blur using sliding sums.
func boxBlurRGBA(src *image.RGBA, radius int) *image.RGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if radius <= 0 || w <= 1 || h <= 1 {
		return src
	}
	if radius > 20 {
		radius = 20
	}

	tmp := image.NewRGBA(image.Rect(0, 0, w, h))
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	win := radius*2 + 1

	// Horizontal pass
	for y := 0; y < h; y++ {
		rowOff := y * src.Stride
		var sumR, sumG, sumB, sumA int
		for k := -radius; k <= radius; k++ {
			sx := min(w-1, max(0, k))
			off := rowOff + sx*4
			sumR += int(src.Pix[off])
			sumG += int(src.Pix[off+1])
			sumB += int(src.Pix[off+2])
			sumA += int(src.Pix[off+3])
		}
		for x := 0; x < w; x++ {
			dstOff := y*tmp.Stride + x*4
			tmp.Pix[dstOff] = uint8(sumR / win)
			tmp.Pix[dstOff+1] = uint8(sumG / win)
			tmp.Pix[dstOff+2] = uint8(sumB / win)
			tmp.Pix[dstOff+3] = uint8(sumA / win)

			remX := max(0, x-radius)
			addX := min(w-1, x+radius+1)
			remOff := rowOff + remX*4
			addOff := rowOff + addX*4
			sumR += int(src.Pix[addOff]) - int(src.Pix[remOff])
			sumG += int(src.Pix[addOff+1]) - int(src.Pix[remOff+1])
			sumB += int(src.Pix[addOff+2]) - int(src.Pix[remOff+2])
			sumA += int(src.Pix[addOff+3]) - int(src.Pix[remOff+3])
		}
	}

	// Vertical pass
	for x := 0; x < w; x++ {
		colOff := x * 4
		var sumR, sumG, sumB, sumA int
		for k := -radius; k <= radius; k++ {
			sy := min(h-1, max(0, k))
			off := sy*tmp.Stride + colOff
			sumR += int(tmp.Pix[off])
			sumG += int(tmp.Pix[off+1])
			sumB += int(tmp.Pix[off+2])
			sumA += int(tmp.Pix[off+3])
		}
		for y := 0; y < h; y++ {
			dstOff := y*dst.Stride + colOff
			dst.Pix[dstOff] = uint8(sumR / win)
			dst.Pix[dstOff+1] = uint8(sumG / win)
			dst.Pix[dstOff+2] = uint8(sumB / win)
			dst.Pix[dstOff+3] = uint8(sumA / win)

			remY := max(0, y-radius)
			addY := min(h-1, y+radius+1)
			remOff := remY*tmp.Stride + colOff
			addOff := addY*tmp.Stride + colOff
			sumR += int(tmp.Pix[addOff]) - int(tmp.Pix[remOff])
			sumG += int(tmp.Pix[addOff+1]) - int(tmp.Pix[remOff+1])
			sumB += int(tmp.Pix[addOff+2]) - int(tmp.Pix[remOff+2])
			sumA += int(tmp.Pix[addOff+3]) - int(tmp.Pix[remOff+3])
		}
	}

	return dst
}
