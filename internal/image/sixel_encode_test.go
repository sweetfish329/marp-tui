package image

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"testing"
)

// decodeSixelSpec is a strict DEC STD 070 reference decoder used to verify encodeSixelTransparent
// round-trip fidelity (unlike charmbracelet/x/ansi/sixel.Decoder, it stops RLE parsing after 1 data byte).
func decodeSixelSpec(sixelSeq string) (*image.RGBA, error) {
	qIdx := strings.IndexByte(sixelSeq, 'q')
	stIdx := strings.Index(sixelSeq, "\x1b\\")
	if qIdx < 0 || stIdx < 0 || stIdx <= qIdx {
		return nil, nil
	}
	data := sixelSeq[qIdx+1 : stIdx]
	n := len(data)
	i := 0

	w, h := 0, 0
	if i < n && data[i] == '"' {
		i++
		var nums []int
		for i < n && ((data[i] >= '0' && data[i] <= '9') || data[i] == ';') {
			end := i
			for end < n && data[end] >= '0' && data[end] <= '9' {
				end++
			}
			v, _ := strconv.Atoi(data[i:end])
			nums = append(nums, v)
			i = end
			if i < n && data[i] == ';' {
				i++
			}
		}
		if len(nums) >= 4 {
			w, h = nums[2], nums[3]
		}
	}

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	palette := make(map[int]color.RGBA)
	curColor := 0
	curX := 0
	bandY := 0

	plotByte := func(ch byte, repeat int) {
		mask := ch - '?'
		col := palette[curColor]
		for r := 0; r < repeat; r++ {
			if curX < w {
				for bit := 0; bit < 6; bit++ {
					if (mask&(1<<bit)) != 0 && (bandY*6+bit) < h {
						img.SetRGBA(curX, bandY*6+bit, col)
					}
				}
			}
			curX++
		}
	}

	for i < n {
		b := data[i]
		switch {
		case b == '-':
			bandY++
			curX = 0
			i++
		case b == '$':
			curX = 0
			i++
		case b == '#':
			i++
			var nums []int
			for i < n && ((data[i] >= '0' && data[i] <= '9') || data[i] == ';') {
				end := i
				for end < n && data[end] >= '0' && data[end] <= '9' {
					end++
				}
				v, _ := strconv.Atoi(data[i:end])
				nums = append(nums, v)
				i = end
				if i < n && data[i] == ';' {
					i++
				}
			}
			if len(nums) > 0 {
				curColor = nums[0]
				if len(nums) >= 5 && nums[1] == 2 {
					palette[curColor] = color.RGBA{
						R: uint8((nums[2]*255 + 50) / 100),
						G: uint8((nums[3]*255 + 50) / 100),
						B: uint8((nums[4]*255 + 50) / 100),
						A: 255,
					}
				}
			}
		case b == '!':
			i++
			end := i
			for end < n && data[end] >= '0' && data[end] <= '9' {
				end++
			}
			count, _ := strconv.Atoi(data[i:end])
			i = end
			if i < n && data[i] >= '?' && data[i] <= '~' {
				plotByte(data[i], max(1, count))
				i++
			}
		case b >= '?' && b <= '~':
			plotByte(b, 1)
			i++
		default:
			i++
		}
	}
	return img, nil
}

func TestEncodeSixelTransparentRoundTrip(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 120, 36))
	// Leave outer frame transparent; draw two distinct colored bars inside
	for y := 6; y < 30; y++ {
		for x := 10; x < 55; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 40, G: 80, B: 160, A: 255})
		}
		for x := 65; x < 110; x++ {
			src.SetRGBA(x, y, color.RGBA{R: 200, G: 60, B: 40, A: 255})
		}
	}

	seq := encodeSixelTransparent(src)
	if !strings.HasPrefix(seq, "\x1bP0;1") {
		t.Fatalf("expected P2=1 Sixel header, got %q", seq[:min(16, len(seq))])
	}

	decoded, err := decodeSixelSpec(seq)
	if err != nil || decoded == nil {
		t.Fatalf("failed to decode sixel: %v", err)
	}

	// Verify transparent corners stayed untouched (A == 0)
	if c := decoded.RGBAAt(0, 0); c.A != 0 {
		t.Errorf("expected (0,0) to remain transparent, got %+v", c)
	}
	if c := decoded.RGBAAt(60, 18); c.A != 0 {
		t.Errorf("expected gap pixel (60,18) to remain transparent, got %+v", c)
	}

	// Verify right-side bar (past 64-bit boundary!) decoded intact with zero corruption
	rightSample := decoded.RGBAAt(90, 18)
	if rightSample.A != 255 || rightSample.R < 190 || rightSample.B > 50 {
		t.Errorf("expected right-side bar pixel (90,18) to match red-orange, got %+v", rightSample)
	}
}

func TestEncodeSixelPhotoQuantizeAndFilter(t *testing.T) {
	// Create a rich >255-color gradient image to exercise the fast O(1) Floyd-Steinberg path
	w, h := 240, 120
	src := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			src.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 255) / w),
				G: uint8((y * 255) / h),
				B: uint8(((x + y) * 255) / (w + h)),
				A: 255,
			})
		}
	}

	seq := encodeSixelTransparent(src)
	if !strings.HasPrefix(seq, "\x1bP0;1") {
		t.Fatalf("expected valid Sixel sequence, got %q", seq[:min(16, len(seq))])
	}
	decoded, err := decodeSixelSpec(seq)
	if err != nil || decoded == nil {
		t.Fatalf("failed to decode quantized Sixel: %v", err)
	}
	// Bottom-right corner should be bright warm-white
	br := decoded.RGBAAt(w-2, h-2)
	if br.A != 255 || br.R < 200 || br.G < 200 {
		t.Errorf("expected bright corner pixel after quantization, got %+v", br)
	}

	// Verify ApplyFilter (opacity + blur + brightness)
	filtered := ApplyFilter(src, ImageFilter{Opacity: 0.5, Brightness: 0.8, Blur: 2}, "#FFFFFF")
	fb := filtered.Bounds()
	if fb.Dx() != w || fb.Dy() != h {
		t.Fatalf("expected filtered bounds %dx%d, got %dx%d", w, h, fb.Dx(), fb.Dy())
	}
	// Top-left (0,0) was dark (0,0,0), blended 50% with #FFFFFF should be ~128
	tl := color.RGBAModel.Convert(filtered.At(0, 0)).(color.RGBA)
	if tl.R < 110 || tl.R > 145 {
		t.Errorf("expected opacity-blended top-left R near 128, got %d", tl.R)
	}
}

func BenchmarkEncodeSixelPhoto(b *testing.B) {
	w, h := 800, 600
	src := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			src.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 255) / w),
				G: uint8((y * 255) / h),
				B: uint8(((x ^ y) * 255) / max(w, h)),
				A: 255,
			})
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = encodeSixelTransparent(src)
	}
}
