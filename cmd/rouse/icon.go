package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"
)

// trayIcon draws the Rouse mark (a sun rising over a horizon) at runtime, so
// the binary needs no icon files. active adds a coral ring (session live).
func trayIcon(active bool) []byte {
	const n = 64
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	amber := color.RGBA{0xFF, 0xB5, 0x47, 0xFF}
	coral := color.RGBA{0xFF, 0x5E, 0x7E, 0xFF}
	dark := color.RGBA{0x12, 0x15, 0x1C, 0xFF}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			// rounded square background
			if !inRounded(x, y, n, 14) {
				continue
			}
			img.Set(x, y, dark)
			cx, cy := float64(x)-32, float64(y)-40
			r := math.Hypot(cx, cy)
			if r < 17 && y < 40 {
				t := float64(x+y) / float64(2*n)
				img.Set(x, y, mix(amber, coral, t))
			}
			if y >= 43 && y <= 46 && x >= 12 && x <= 52 {
				img.Set(x, y, color.RGBA{0xEE, 0xF0, 0xF4, 0xFF})
			}
			if active && !inRounded(x, y, n-2, 14) {
				img.Set(x, y, coral)
			}
		}
	}
	if active {
		for y := 2; y < 18; y++ {
			for x := 46; x < 62; x++ {
				if math.Hypot(float64(x-54), float64(y-10)) < 7 {
					img.Set(x, y, color.RGBA{0x34, 0xD3, 0x99, 0xFF})
				}
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	if runtime.GOOS == "windows" {
		return pngToICO(buf.Bytes(), n)
	}
	return buf.Bytes()
}

func inRounded(x, y, n, r int) bool {
	cx, cy := x, y
	if x < r {
		cx = r
	} else if x >= n-r {
		cx = n - r - 1
	}
	if y < r {
		cy = r
	} else if y >= n-r {
		cy = n - r - 1
	}
	return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r*r
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), 255}
}

// pngToICO wraps a PNG in an ICO container (Windows Vista+).
func pngToICO(p []byte, size int) []byte {
	var b bytes.Buffer
	binary.Write(&b, binary.LittleEndian, []uint16{0, 1, 1})
	b.Write([]byte{byte(size), byte(size), 0, 0})
	binary.Write(&b, binary.LittleEndian, []uint16{1, 32})
	binary.Write(&b, binary.LittleEndian, []uint32{uint32(len(p)), 22})
	b.Write(p)
	return b.Bytes()
}
