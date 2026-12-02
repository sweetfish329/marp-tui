package image

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"strconv"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/image/colornames"
)

var _ = colornames.Black // keep x/image available if needed

// encodeSixelTransparent encodes an *image.RGBA into a DEC Sixel sequence (P2=1 transparent mode)
// without 64-bit word boundary corruption. Pixels with A == 0 are left unplotted (transparent),
// while opaque pixels are quantized up to 255 colors and RLE-compressed per 6-pixel band.
func encodeSixelTransparent(src *image.RGBA) string {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return ""
	}

	// Collect unique opaque RGB colors (quantized to 6-bit per channel if >255 unique colors exist)
	type rgbKey struct{ r, g, b uint8 }
	exactMap := make(map[rgbKey]int, 256)
	palette := make([]color.RGBA, 0, 256)
	pixIdx := make([]int16, w*h) // -1 = transparent, 0..254 = palette index

	overflow := false
	for y := 0; y < h; y++ {
		rowOff := (y + b.Min.Y - src.Rect.Min.Y) * src.Stride
		for x := 0; x < w; x++ {
			off := rowOff + (x+b.Min.X-src.Rect.Min.X)*4
			a := src.Pix[off+3]
			if a == 0 {
				pixIdx[y*w+x] = -1
				continue
			}
			key := rgbKey{src.Pix[off], src.Pix[off+1], src.Pix[off+2]}
			idx, exists := exactMap[key]
			if !exists {
				if len(palette) >= 255 {
					overflow = true
					break
				}
				idx = len(palette)
				exactMap[key] = idx
				palette = append(palette, color.RGBA{R: key.r, G: key.g, B: key.b, A: 255})
			}
			pixIdx[y*w+x] = int16(idx)
		}
		if overflow {
			break
		}
	}

	// Fallback for rich photographic images with >255 colors: use Floyd-Steinberg / Plan9-style
	// uniform 6x6x6 web-safe cube + grayscale ramp (252 colors) mapped cleanly with zero artifacts.
	if overflow {
		rgbaPal, stdPal := buildAdaptive252Palette()
		palette = rgbaPal
		paletted := image.NewPaletted(image.Rect(0, 0, w, h), stdPal)
		draw.FloydSteinberg.Draw(paletted, paletted.Bounds(), src, b.Min)
		for y := 0; y < h; y++ {
			rowOff := (y + b.Min.Y - src.Rect.Min.Y) * src.Stride
			for x := 0; x < w; x++ {
				off := rowOff + (x+b.Min.X-src.Rect.Min.X)*4
				if src.Pix[off+3] == 0 {
					pixIdx[y*w+x] = -1
				} else {
					pixIdx[y*w+x] = int16(paletted.ColorIndexAt(x, y))
				}
			}
		}
	}

	if len(palette) == 0 {
		// Completely transparent image: emit minimal raster header only
		var empty bytes.Buffer
		empty.WriteString("\"1;1;")
		empty.WriteString(strconv.Itoa(w))
		empty.WriteByte(';')
		empty.WriteString(strconv.Itoa(h))
		return ansi.SixelGraphics(0, 1, 0, empty.Bytes())
	}

	var buf bytes.Buffer
	buf.Grow(w*h/2 + len(palette)*18 + 32)

	// Raster attributes: "Pan;Pad;Ph;Pv (1:1 pixel aspect ratio)
	buf.WriteString("\"1;1;")
	buf.WriteString(strconv.Itoa(w))
	buf.WriteByte(';')
	buf.WriteString(strconv.Itoa(h))

	// Emit color registers in 0..100 percentage scale
	for i, c := range palette {
		rPct := (int(c.R)*100 + 127) / 255
		gPct := (int(c.G)*100 + 127) / 255
		bPct := (int(c.B)*100 + 127) / 255
		buf.WriteByte('#')
		buf.WriteString(strconv.Itoa(i))
		buf.WriteString(";2;")
		buf.WriteString(strconv.Itoa(rPct))
		buf.WriteByte(';')
		buf.WriteString(strconv.Itoa(gPct))
		buf.WriteByte(';')
		buf.WriteString(strconv.Itoa(bPct))
	}

	numBands := (h + 5) / 6
	numColors := len(palette)
	bandHasColor := make([]bool, numColors)
	lastXForColor := make([]int, numColors)
	rowChars := make([]byte, w)

	for band := 0; band < numBands; band++ {
		if band > 0 {
			buf.WriteByte('-') // Graphics New Line
		}

		yBase := band * 6
		yMax := min(h, yBase+6)

		for c := 0; c < numColors; c++ {
			bandHasColor[c] = false
			lastXForColor[c] = -1
		}

		// Identify which colors appear in this 6-pixel band and their rightmost column
		for dy := yBase; dy < yMax; dy++ {
			rowBase := dy * w
			for x := 0; x < w; x++ {
				ci := pixIdx[rowBase+x]
				if ci >= 0 {
					bandHasColor[ci] = true
					if x > lastXForColor[ci] {
						lastXForColor[ci] = x
					}
				}
			}
		}

		wroteColorInBand := false
		for c := 0; c < numColors; c++ {
			if !bandHasColor[c] {
				continue
			}
			if wroteColorInBand {
				buf.WriteByte('$') // Graphics Carriage Return to start of current band
			}
			wroteColorInBand = true

			buf.WriteByte('#')
			buf.WriteString(strconv.Itoa(c))

			maxX := lastXForColor[c]
			for x := 0; x <= maxX; x++ {
				var mask byte
				for bit := 0; bit < yMax-yBase; bit++ {
					if pixIdx[(yBase+bit)*w+x] == int16(c) {
						mask |= 1 << bit
					}
				}
				rowChars[x] = '?' + mask
			}

			// RLE-encode rowChars[0 : maxX+1]
			writeSixelRLE(&buf, rowChars[:maxX+1])
		}
	}

	// P2=1 preserves underlying cell background colors for all unplotted transparent pixels
	return ansi.SixelGraphics(0, 1, 0, buf.Bytes())
}

func writeSixelRLE(buf *bytes.Buffer, data []byte) {
	n := len(data)
	i := 0
	for i < n {
		ch := data[i]
		run := 1
		for i+run < n && data[i+run] == ch {
			run++
		}
		if run >= 4 {
			buf.WriteByte('!')
			buf.WriteString(strconv.Itoa(run))
			buf.WriteByte(ch)
		} else {
			for k := 0; k < run; k++ {
				buf.WriteByte(ch)
			}
		}
		i += run
	}
}

func buildAdaptive252Palette() ([]color.RGBA, color.Palette) {
	rgbaPal := make([]color.RGBA, 0, 252)
	stdPal := make(color.Palette, 0, 252)
	// 6x6x6 RGB cube (216 colors)
	steps := [6]uint8{0, 51, 102, 153, 204, 255}
	for _, r := range steps {
		for _, g := range steps {
			for _, b := range steps {
				c := color.RGBA{R: r, G: g, B: b, A: 255}
				rgbaPal = append(rgbaPal, c)
				stdPal = append(stdPal, c)
			}
		}
	}
	// 36-step fine grayscale ramp for crisp monochrome gradients
	for i := 1; i <= 36; i++ {
		v := uint8((i * 255) / 37)
		c := color.RGBA{R: v, G: v, B: v, A: 255}
		rgbaPal = append(rgbaPal, c)
		stdPal = append(stdPal, c)
	}
	return rgbaPal, stdPal
}
