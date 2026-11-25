package traymenu

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
)

const iconSize = 32

// The mark uses the handover's 120-unit geometry. A flat Night canvas keeps its
// primary-text beam and amber dot legible on either light or dark system trays.
// State badges occupy the otherwise empty lower-right corner, outside the mark.
func artwork(state State) *image.NRGBA {
	canvas := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	const samples = 8
	for y := range iconSize {
		for x := range iconSize {
			red, green, blue, covered := 0, 0, 0, 0
			for sy := range samples {
				for sx := range samples {
					px := (float64(x) + (float64(sx)+0.5)/samples) * 120 / iconSize
					py := (float64(y) + (float64(sy)+0.5)/samples) * 120 / iconSize
					if !roundedCanvas(px, py) {
						continue
					}
					pixel := color.NRGBA{R: 0x0D, G: 0x10, B: 0x13, A: 255}
					primary := color.NRGBA{R: 0xEE, G: 0xF1, B: 0xF3, A: 255}
					if inTriangle(px, py, 52, 66, 88, 10, 110, 34) {
						pixel = primary
					}
					if (px-36)*(px-36)+(py-84)*(py-84) <= 17*17 {
						pixel = color.NRGBA{R: 0xF5, G: 0xA5, B: 0x24, A: 255}
					}
					if stateBadge(state, px, py) {
						pixel = primary
					}
					red += int(pixel.R)
					green += int(pixel.G)
					blue += int(pixel.B)
					covered++
				}
			}
			if covered > 0 {
				// Coverage determines alpha, not a shadow or tinted background.
				canvas.SetNRGBA(x, y, color.NRGBA{R: byte(red / covered), G: byte(green / covered), B: byte(blue / covered), A: byte(covered * 255 / (samples * samples))}) // #nosec G115 -- channel averages and coverage are bounded to 0..255.
			}
		}
	}
	return canvas
}

func roundedCanvas(x, y float64) bool {
	cx, cy := min(max(x, 24), 96), min(max(y, 24), 96)
	return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= 24*24
}

func inTriangle(x, y, ax, ay, bx, by, cx, cy float64) bool {
	a := (x-bx)*(ay-by) - (ax-bx)*(y-by)
	b := (x-cx)*(by-cy) - (bx-cx)*(y-cy)
	c := (x-ax)*(cy-ay) - (cx-ax)*(y-ay)
	return (a >= 0 && b >= 0 && c >= 0) || (a <= 0 && b <= 0 && c <= 0)
}

func onLine(x, y, ax, ay, bx, by, width float64) bool {
	dx, dy := bx-ax, by-ay
	fraction := min(max(((x-ax)*dx+(y-ay)*dy)/(dx*dx+dy*dy), 0), 1)
	x, y = x-(ax+fraction*dx), y-(ay+fraction*dy)
	return x*x+y*y <= width*width/4
}

func stateBadge(state State, x, y float64) bool {
	switch state {
	case Paused:
		return y >= 80 && y <= 106 && ((x >= 76 && x <= 86) || (x >= 98 && x <= 108))
	case Sharing:
		return onLine(x, y, 76, 106, 108, 76, 5) || onLine(x, y, 88, 76, 108, 76, 5) || onLine(x, y, 108, 76, 108, 96, 5)
	case Warning:
		return onLine(x, y, 88, 78, 110, 106, 4) || onLine(x, y, 110, 106, 66, 106, 4) || onLine(x, y, 66, 106, 88, 78, 4) ||
			(x >= 86 && x <= 90 && y >= 88 && y <= 96) || ((x-88)*(x-88)+(y-101)*(y-101) <= 4)
	}
	return false
}

// Icon returns a Windows ICO with one antialiased 32-bit DIB and a valid AND mask.
func Icon(state State) []byte {
	const (
		bitmapBytes = iconSize * iconSize * 4
		maskStride  = ((iconSize + 31) / 32) * 4
		imageBytes  = 40 + bitmapBytes + maskStride*iconSize
		imageOffset = 22
	)
	icon := make([]byte, imageOffset+imageBytes)
	binary.LittleEndian.PutUint16(icon[2:4], 1)
	binary.LittleEndian.PutUint16(icon[4:6], 1)
	icon[6], icon[7] = iconSize, iconSize
	binary.LittleEndian.PutUint16(icon[10:12], 1)
	binary.LittleEndian.PutUint16(icon[12:14], 32)
	binary.LittleEndian.PutUint32(icon[14:18], imageBytes)
	binary.LittleEndian.PutUint32(icon[18:22], imageOffset)
	dib := icon[imageOffset:]
	binary.LittleEndian.PutUint32(dib[0:4], 40)
	binary.LittleEndian.PutUint32(dib[4:8], iconSize)
	binary.LittleEndian.PutUint32(dib[8:12], iconSize*2)
	binary.LittleEndian.PutUint16(dib[12:14], 1)
	binary.LittleEndian.PutUint16(dib[14:16], 32)
	binary.LittleEndian.PutUint32(dib[20:24], bitmapBytes)
	bitmap := artwork(state)
	for y := range iconSize {
		for x := range iconSize {
			pixel := bitmap.NRGBAAt(x, y)
			row := iconSize - 1 - y
			offset := 40 + (row*iconSize+x)*4
			dib[offset], dib[offset+1], dib[offset+2], dib[offset+3] = pixel.B, pixel.G, pixel.R, pixel.A
			if pixel.A == 0 {
				dib[40+bitmapBytes+row*maskStride+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	return icon
}

// PNG returns the same artwork for macOS/Linux tray backends.
func PNG(state State) []byte {
	var output bytes.Buffer
	_ = png.Encode(&output, artwork(state)) // bytes.Buffer cannot fail writes.
	return output.Bytes()
}
