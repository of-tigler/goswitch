package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"unsafe"
)

var procCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")

// buildTrayIcon creates a 32x32 native HICON in memory using PNG-encoded RGBA image.
// active=true -> blue badge with white "GS"; active=false -> gray badge.
func buildTrayIcon(active bool) uintptr {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	bg := color.NRGBA{R: 37, G: 99, B: 235, A: 255} // Blue #2563EB
	border := color.NRGBA{R: 29, G: 78, B: 216, A: 255}
	if !active {
		bg = color.NRGBA{R: 107, G: 114, B: 128, A: 255} // Gray #6B7280
		border = color.NRGBA{R: 75, G: 85, B: 99, A: 255}
	}
	fg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	// Draw rounded square
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// Cut 3px corners for rounded look
			dx := minInt(x, size-1-x)
			dy := minInt(y, size-1-y)
			if dx+dy < 4 {
				continue
			}
			if dx == 0 || dy == 0 || dx+dy == 4 {
				img.SetNRGBA(x, y, border)
			} else {
				img.SetNRGBA(x, y, bg)
			}
		}
	}

	// Draw crisp 5x7 pixel-art letters "G" and "S" scaled 2x (each 10x14)
	glyphG := []string{
		" ### ",
		"#   #",
		"#    ",
		"# ###",
		"#   #",
		"#   #",
		" ### ",
	}
	glyphS := []string{
		" ### ",
		"#   #",
		"#    ",
		" ### ",
		"    #",
		"#   #",
		" ### ",
	}

	drawGlyph(img, glyphG, 4, 9, 2, fg)
	drawGlyph(img, glyphS, 18, 9, 2, fg)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return 0
	}
	b := buf.Bytes()
	hIcon, _, _ := procCreateIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&b[0])),
		uintptr(len(b)),
		1,          // fIcon = TRUE
		0x00030000, // dwVer
		size,
		size,
		0,
	)
	return hIcon
}

func drawGlyph(img *image.NRGBA, rows []string, ox, oy, scale int, col color.NRGBA) {
	for ry, row := range rows {
		for rx, ch := range row {
			if ch == '#' {
				for sy := 0; sy < scale; sy++ {
					for sx := 0; sx < scale; sx++ {
						img.SetNRGBA(ox+rx*scale+sx, oy+ry*scale+sy, col)
					}
				}
			}
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
