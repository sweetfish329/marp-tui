package image

import (
	"bytes"
	"image"
	"image/color"
	"runtime"
	"strconv"
	"sync"

	"github.com/charmbracelet/x/ansi"
)

var (
	adaptive252Once    sync.Once
	adaptive252RGBAPal []color.RGBA
	adaptive252Steps   = [6]uint8{0, 51, 102, 153, 204, 255}
)

func getAdaptive252Palette() []color.RGBA {
	adaptive252Once.Do(func() {
		pal := make([]color.RGBA, 0, 252)
		// 6x6x6 RGB cube (216 colors)
		for _, r := range adaptive252Steps {
			for _, g := range adaptive252Steps {
				for _, b := range adaptive252Steps {
					pal = append(pal, color.RGBA{R: r, G: g, B: b, A: 255})
				}
			}
		}
		// 36-step fine grayscale ramp for crisp monochrome gradients
		for i := 1; i <= 36; i++ {
			v := uint8((i * 255) / 37)
			pal = append(pal, color.RGBA{R: v, G: v, B: v, A: 255})
		}
		adaptive252RGBAPal = pal
	})
	return adaptive252RGBAPal
}

// nearest252Index maps an RGB triplet to the closest color in the 252-color adaptive palette in O(1) time.
func nearest252Index(r, g, b int, pal []color.RGBA) int {
	ri := (r*5 + 127) / 255
	gi := (g*5 + 127) / 255
	bi := (b*5 + 127) / 255
	cubeIdx := ri*36 + gi*6 + bi

	cc := pal[cubeIdx]
	dr := r - int(cc.R)
	dg := g - int(cc.G)
	db := b - int(cc.B)
	bestDist := dr*dr + dg*dg + db*db
	bestIdx := cubeIdx

	// Check nearest entry on the 36-step grayscale ramp
	gray := (r*77 + g*150 + b*29) >> 8
	giRamp := (gray*37+127)/255 - 1
	if giRamp >= 0 && giRamp < 36 {
		gIdx := 216 + giRamp
		gc := pal[gIdx]
		gdr := r - int(gc.R)
		gdg := g - int(gc.G)
		gdb := b - int(gc.B)
		gDist := gdr*gdr + gdg*gdg + gdb*gdb
		if gDist < bestDist {
			bestIdx = gIdx
		}
	}
	return bestIdx
}

// quantizeFast252 performs O(1)-per-pixel Floyd-Steinberg error diffusion into the 252-color palette.
func quantizeFast252(src *image.RGBA, b image.Rectangle, w, h int, pixIdx []int16, pal []color.RGBA) {
	// Two rolling rows of RGB error accumulators (scaled by 16 for exact integer Floyd-Steinberg)
	errCur := make([]int32, (w+2)*3)
	errNext := make([]int32, (w+2)*3)

	clamp255 := func(v int) int {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return v
	}

	minXOff := b.Min.X - src.Rect.Min.X
	minYOff := b.Min.Y - src.Rect.Min.Y

	for y := 0; y < h; y++ {
		clear(errNext)
		rowOff := (y + minYOff) * src.Stride
		dstRow := y * w

		for x := 0; x < w; x++ {
			off := rowOff + (x+minXOff)*4
			if src.Pix[off+3] == 0 {
				pixIdx[dstRow+x] = -1
				continue
			}

			eOff := (x + 1) * 3
			r := clamp255(int(src.Pix[off]) + int((errCur[eOff]+8)>>4))
			g := clamp255(int(src.Pix[off+1]) + int((errCur[eOff+1]+8)>>4))
			bl := clamp255(int(src.Pix[off+2]) + int((errCur[eOff+2]+8)>>4))

			idx := nearest252Index(r, g, bl, pal)
			pixIdx[dstRow+x] = int16(idx)

			c := pal[idx]
			er := int32(r - int(c.R))
			eg := int32(g - int(c.G))
			eb := int32(bl - int(c.B))

			// Right neighbor (7/16)
			rOff := eOff + 3
			errCur[rOff] += er * 7
			errCur[rOff+1] += eg * 7
			errCur[rOff+2] += eb * 7

			// Bottom-left (3/16), bottom (5/16), bottom-right (1/16)
			blOff := eOff - 3
			errNext[blOff] += er * 3
			errNext[blOff+1] += eg * 3
			errNext[blOff+2] += eb * 3

			errNext[eOff] += er * 5
			errNext[eOff+1] += eg * 5
			errNext[eOff+2] += eb * 5

			errNext[rOff] += er
			errNext[rOff+1] += eg
			errNext[rOff+2] += eb
		}
		errCur, errNext = errNext, errCur
	}
}

// encodeSixelTransparent encodes an *image.RGBA into a DEC Sixel sequence (P2=1 transparent mode)
// without 64-bit word boundary corruption. Pixels with A == 0 are left unplotted (transparent),
// while opaque pixels are quantized up to 255 colors and RLE-compressed per 6-pixel band.
func encodeSixelTransparent(src *image.RGBA) string {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return ""
	}

	// Collect unique opaque RGB colors (fast path for headings/diagrams with <=255 colors)
	exactMap := make(map[uint32]int16, 256)
	palette := make([]color.RGBA, 0, 256)
	pixIdx := make([]int16, w*h) // -1 = transparent, 0..254 = palette index

	minXOff := b.Min.X - src.Rect.Min.X
	minYOff := b.Min.Y - src.Rect.Min.Y
	overflow := false
	for y := 0; y < h; y++ {
		rowOff := (y + minYOff) * src.Stride
		dstRow := y * w
		for x := 0; x < w; x++ {
			off := rowOff + (x+minXOff)*4
			if src.Pix[off+3] == 0 {
				pixIdx[dstRow+x] = -1
				continue
			}
			r, g, bl := src.Pix[off], src.Pix[off+1], src.Pix[off+2]
			key := uint32(r)<<16 | uint32(g)<<8 | uint32(bl)
			idx, exists := exactMap[key]
			if !exists {
				if len(palette) >= 255 {
					overflow = true
					break
				}
				idx = int16(len(palette))
				exactMap[key] = idx
				palette = append(palette, color.RGBA{R: r, G: g, B: bl, A: 255})
			}
			pixIdx[dstRow+x] = idx
		}
		if overflow {
			break
		}
	}

	// Fast O(1) Floyd-Steinberg fallback for photographic images with >255 colors
	if overflow {
		palette = getAdaptive252Palette()
		quantizeFast252(src, b, w, h, pixIdx, palette)
	}

	if len(palette) == 0 {
		// Completely transparent image: emit minimal raster header only
		var empty []byte
		empty = append(empty, "\"1;1;"...)
		empty = strconv.AppendInt(empty, int64(w), 10)
		empty = append(empty, ';')
		empty = strconv.AppendInt(empty, int64(h), 10)
		return ansi.SixelGraphics(0, 1, 0, empty)
	}

	// Build header + color registers
	header := make([]byte, 0, len(palette)*18+32)
	header = append(header, "\"1;1;"...)
	header = strconv.AppendInt(header, int64(w), 10)
	header = append(header, ';')
	header = strconv.AppendInt(header, int64(h), 10)

	for i, c := range palette {
		rPct := (int(c.R)*100 + 127) / 255
		gPct := (int(c.G)*100 + 127) / 255
		bPct := (int(c.B)*100 + 127) / 255
		header = append(header, '#')
		header = strconv.AppendInt(header, int64(i), 10)
		header = append(header, ";2;"...)
		header = strconv.AppendInt(header, int64(rPct), 10)
		header = append(header, ';')
		header = strconv.AppendInt(header, int64(gPct), 10)
		header = append(header, ';')
		header = strconv.AppendInt(header, int64(bPct), 10)
	}

	numBands := (h + 5) / 6
	numColors := len(palette)

	workers := 1
	if numBands >= 16 && w*h >= 32768 {
		workers = min(4, max(1, runtime.NumCPU()))
	}

	if workers == 1 {
		out := make([]byte, 0, len(header)+w*h/2)
		out = append(out, header...)
		out = encodeBandRange(out, pixIdx, w, h, numColors, 0, numBands)
		return ansi.SixelGraphics(0, 1, 0, out)
	}

	chunks := make([][]byte, workers)
	var wg sync.WaitGroup
	bandsPerWorker := (numBands + workers - 1) / workers
	for wi := 0; wi < workers; wi++ {
		startBand := wi * bandsPerWorker
		endBand := min(numBands, startBand+bandsPerWorker)
		if startBand >= endBand {
			continue
		}
		wg.Add(1)
		go func(idx, sb, eb int) {
			defer wg.Done()
			est := (eb - sb) * w * 2
			chunks[idx] = encodeBandRange(make([]byte, 0, est), pixIdx, w, h, numColors, sb, eb)
		}(wi, startBand, endBand)
	}
	wg.Wait()

	totalLen := len(header)
	for _, ch := range chunks {
		totalLen += len(ch)
	}
	var buf bytes.Buffer
	buf.Grow(totalLen)
	buf.Write(header)
	for _, ch := range chunks {
		buf.Write(ch)
	}

	// P2=1 preserves underlying cell background colors for all unplotted transparent pixels
	return ansi.SixelGraphics(0, 1, 0, buf.Bytes())
}

// encodeBandRange encodes Sixel bands [startBand, endBand) using a single-pass per-band mask builder.
func encodeBandRange(out []byte, pixIdx []int16, w, h, numColors, startBand, endBand int) []byte {
	colorSlot := make([]int16, numColors)
	for i := range colorSlot {
		colorSlot[i] = -1
	}
	usedColors := make([]int16, 0, min(numColors, 64))
	lastX := make([]int, 0, min(numColors, 64))
	// Flat mask buffer: masks[slot*w + x] holds the 6-bit vertical mask for usedColors[slot] at column x.
	masks := make([]byte, 0, min(numColors, 64)*w)

	for band := startBand; band < endBand; band++ {
		if band > 0 {
			out = append(out, '-') // Graphics New Line
		}

		yBase := band * 6
		yMax := min(h, yBase+6)

		// Single pass over the 6 rows of this band: discover active colors and populate bitmasks simultaneously.
		for bit := 0; bit < yMax-yBase; bit++ {
			bitMask := byte(1 << bit)
			rowBase := (yBase + bit) * w
			for x := 0; x < w; x++ {
				ci := pixIdx[rowBase+x]
				if ci < 0 {
					continue
				}
				slot := colorSlot[ci]
				if slot < 0 {
					slot = int16(len(usedColors))
					colorSlot[ci] = slot
					usedColors = append(usedColors, ci)
					lastX = append(lastX, x)
					prevLen := len(masks)
					if cap(masks) < prevLen+w {
						grown := make([]byte, prevLen+w, max(cap(masks)*2, prevLen+w))
						copy(grown, masks)
						masks = grown
					} else {
						masks = masks[:prevLen+w]
						clear(masks[prevLen:])
					}
				} else if x > lastX[slot] {
					lastX[slot] = x
				}
				masks[int(slot)*w+x] |= bitMask
			}
		}

		for slot, ci := range usedColors {
			if slot > 0 {
				out = append(out, '$') // Graphics Carriage Return to start of current band
			}
			out = append(out, '#')
			out = strconv.AppendInt(out, int64(ci), 10)

			rowStart := slot * w
			maxX := lastX[slot]
			out = appendSixelRLE(out, masks[rowStart:rowStart+maxX+1])

			// Reset slot state for next band
			colorSlot[ci] = -1
		}
		usedColors = usedColors[:0]
		lastX = lastX[:0]
		masks = masks[:0]
	}

	return out
}

func appendSixelRLE(out []byte, maskRow []byte) []byte {
	n := len(maskRow)
	i := 0
	for i < n {
		m := maskRow[i]
		ch := '?' + m
		run := 1
		for i+run < n && maskRow[i+run] == m {
			run++
		}
		if run >= 4 {
			out = append(out, '!')
			out = strconv.AppendInt(out, int64(run), 10)
			out = append(out, ch)
		} else {
			for k := 0; k < run; k++ {
				out = append(out, ch)
			}
		}
		i += run
	}
	return out
}
