package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"unsafe"
)

var procCreateIconFromResourceEx = user32.NewProc("CreateIconFromResourceEx")

var pixelGlyphs = map[rune][]string{
	'G': {
		" ### ",
		"#   #",
		"#    ",
		"# ###",
		"#   #",
		"#   #",
		" ### ",
	},
	'S': {
		" ### ",
		"#   #",
		"#    ",
		" ### ",
		"    #",
		"#   #",
		" ### ",
	},
	'E': {
		"#####",
		"#    ",
		"#    ",
		"#### ",
		"#    ",
		"#    ",
		"#####",
	},
	'N': {
		"#   #",
		"##  #",
		"# # #",
		"# # #",
		"#  ##",
		"#   #",
		"#   #",
	},
	'R': {
		"#### ",
		"#   #",
		"#   #",
		"#### ",
		"# #  ",
		"#  # ",
		"#   #",
	},
	'U': {
		"#   #",
		"#   #",
		"#   #",
		"#   #",
		"#   #",
		"#   #",
		" ### ",
	},
}

// buildBadgeIcon creates a 32x32 native HICON in memory with two 5x7 pixel-art letters.
func buildBadgeIcon(leftCh, rightCh rune, bg, border color.NRGBA) uintptr {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	fg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	// Draw rounded square
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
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

	if g1, ok := pixelGlyphs[leftCh]; ok {
		drawGlyph(img, g1, 4, 9, 2, fg)
	}
	if g2, ok := pixelGlyphs[rightCh]; ok {
		drawGlyph(img, g2, 18, 9, 2, fg)
	}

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

// buildTrayIcon creates a 32x32 native HICON for the given layout and active state.
// active=false -> gray "GS"; LangEN -> blue "EN"; LangRU -> red "RU"; unknown -> blue "GS".
func buildTrayIcon(lang Lang, active bool) uintptr {
	if !active {
		return buildBadgeIcon('G', 'S',
			color.NRGBA{R: 107, G: 114, B: 128, A: 255}, // Gray #6B7280
			color.NRGBA{R: 75, G: 85, B: 99, A: 255},
		)
	}
	switch lang {
	case LangEN:
		return buildBadgeIcon('E', 'N',
			color.NRGBA{R: 37, G: 99, B: 235, A: 255}, // Blue #2563EB
			color.NRGBA{R: 29, G: 78, B: 216, A: 255},
		)
	case LangRU:
		return buildBadgeIcon('R', 'U',
			color.NRGBA{R: 220, G: 38, B: 38, A: 255}, // Red #DC2626
			color.NRGBA{R: 185, G: 28, B: 28, A: 255},
		)
	default:
		return buildBadgeIcon('G', 'S',
			color.NRGBA{R: 37, G: 99, B: 235, A: 255},
			color.NRGBA{R: 29, G: 78, B: 216, A: 255},
		)
	}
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
