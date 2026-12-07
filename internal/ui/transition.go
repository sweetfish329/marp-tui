package ui

import (
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/sweetfish329/marp-tui/internal/config"
	"github.com/sweetfish329/marp-tui/internal/renderer"
)

const (
	transitionTargetFrameMs = 20
	transitionMinSteps      = 4
	transitionMaxSteps      = 60
)

// TransitionTickMsg advances an active slide transition by one frame.
type TransitionTickMsg struct {
	Gen uint64
}

// TransitionOverlaysReadyMsg delivers pixel-layer overlays and prewarmed fade frames
// generated concurrently in a background goroutine while the slide transition animates.
type TransitionOverlaysReadyMsg struct {
	Gen      uint64
	Overlays []renderer.GraphicOverlay
}

type transitionState struct {
	active        bool
	gen           uint64
	mode          string
	direction     int // +1 forward (next), -1 backward (prev)
	step          int
	totalSteps    int
	interval      time.Duration
	fromFrame     string
	toFrame       string
	finalOverlays []renderer.GraphicOverlay
	overlaysReady bool
}

func computeTransitionTiming(durationMs int) (int, time.Duration) {
	if durationMs < config.MinTransitionDurationMs {
		durationMs = config.MinTransitionDurationMs
	}
	if durationMs > config.MaxTransitionDurationMs {
		durationMs = config.MaxTransitionDurationMs
	}
	steps := int(math.Round(float64(durationMs) / float64(transitionTargetFrameMs)))
	steps = max(transitionMinSteps, min(transitionMaxSteps, steps))
	intervalMs := max(12, durationMs/steps)
	return steps, time.Duration(intervalMs) * time.Millisecond
}

func (ts *transitionState) cancel() {
	ts.active = false
	ts.fromFrame = ""
	ts.toFrame = ""
	ts.finalOverlays = nil
	ts.overlaysReady = false
}

func (ts *transitionState) progress() float64 {
	if ts.totalSteps <= 0 {
		return 1.0
	}
	p := float64(ts.step) / float64(ts.totalSteps)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

func easeOutCubic(t float64) float64 {
	inv := 1.0 - t
	return 1.0 - inv*inv*inv
}

// renderTransitionFrame renders an intermediate frame between fromFrame and toFrame.
func renderTransitionFrame(ts transitionState, width, height int) string {
	if !ts.active || width <= 0 || height <= 0 {
		return ts.toFrame
	}
	p := ts.progress()
	if p >= 1.0 {
		return ts.toFrame
	}

	switch ts.mode {
	case config.TransitionFade:
		return renderFadeFrame(ts.fromFrame, ts.toFrame, p)
	case config.TransitionSlide:
		return renderSlideFrame(ts.fromFrame, ts.toFrame, width, height, p, ts.direction, false)
	case config.TransitionSlideVertical:
		return renderSlideFrame(ts.fromFrame, ts.toFrame, width, height, p, ts.direction, true)
	default:
		return ts.toFrame
	}
}

// renderSlideFrame composites two frames sliding horizontally or vertically using lipgloss.Compositor.
func renderSlideFrame(fromFrame, toFrame string, width, height int, progress float64, direction int, vertical bool) string {
	eased := easeOutCubic(progress)

	var fromX, fromY, toX, toY int
	if vertical {
		offset := int(math.Round(float64(height) * eased))
		if direction >= 0 {
			fromY = -offset
			toY = height - offset
		} else {
			fromY = offset
			toY = -(height - offset)
		}
	} else {
		offset := int(math.Round(float64(width) * eased))
		if direction >= 0 {
			fromX = -offset
			toX = width - offset
		} else {
			fromX = offset
			toX = -(width - offset)
		}
	}

	fromLayer := lipgloss.NewLayer(fromFrame).X(fromX).Y(fromY).Z(0)
	toLayer := lipgloss.NewLayer(toFrame).X(toX).Y(toY).Z(1)
	comp := lipgloss.NewCompositor(fromLayer, toLayer)

	scr := uv.NewScreenBuffer(width, height)
	comp.Draw(scr, image.Rect(0, 0, width, height))
	return scr.Render()
}

// renderFadeFrame performs a lightweight two-stage cross-fade via 24-bit ANSI RGB blending
// against the dark stage color (#0F1117), preserving all cell widths and box characters intact.
func renderFadeFrame(fromFrame, toFrame string, progress float64) string {
	const (
		baseR = 15
		baseG = 17
		baseB = 23
	)
	if progress < 0.5 {
		alpha := 1.0 - (progress * 2.0)
		return dimTrueColorANSI(fromFrame, alpha, baseR, baseG, baseB)
	}
	alpha := (progress - 0.5) * 2.0
	return dimTrueColorANSI(toFrame, alpha, baseR, baseG, baseB)
}

// dimTrueColorANSI blends 24-bit SGR colors (38;2;R;G;B / 48;2;R;G;B) toward (baseR, baseG, baseB).
func dimTrueColorANSI(s string, alpha float64, baseR, baseG, baseB int) string {
	if alpha >= 0.99 {
		return s
	}
	if alpha < 0 {
		alpha = 0
	}

	var out strings.Builder
	out.Grow(len(s))

	n := len(s)
	i := 0
	for i < n {
		if s[i] == '\x1b' && i+1 < n && s[i+1] == '[' {
			j := i + 2
			for j < n && !(s[j] >= 0x40 && s[j] <= 0x7E) {
				j++
			}
			if j < n && s[j] == 'm' {
				params := s[i+2 : j]
				if strings.Contains(params, ";2;") {
					out.WriteString("\x1b[")
					out.WriteString(blendSGRParams(params, alpha, baseR, baseG, baseB))
					out.WriteByte('m')
				} else {
					out.WriteString(s[i : j+1])
				}
				i = j + 1
				continue
			}
		}
		out.WriteByte(s[i])
		i++
	}
	return out.String()
}

func blendSGRParams(params string, alpha float64, baseR, baseG, baseB int) string {
	parts := strings.Split(params, ";")
	inv := 1.0 - alpha
	for idx := 0; idx+4 < len(parts); idx++ {
		if (parts[idx] == "38" || parts[idx] == "48") && parts[idx+1] == "2" {
			r, errR := strconv.Atoi(parts[idx+2])
			g, errG := strconv.Atoi(parts[idx+3])
			b, errB := strconv.Atoi(parts[idx+4])
			if errR == nil && errG == nil && errB == nil {
				nr := int(math.Round(float64(r)*alpha + float64(baseR)*inv))
				ng := int(math.Round(float64(g)*alpha + float64(baseG)*inv))
				nb := int(math.Round(float64(b)*alpha + float64(baseB)*inv))
				parts[idx+2] = strconv.Itoa(max(0, min(255, nr)))
				parts[idx+3] = strconv.Itoa(max(0, min(255, ng)))
				parts[idx+4] = strconv.Itoa(max(0, min(255, nb)))
				idx += 4
			}
		}
	}
	return strings.Join(parts, ";")
}
