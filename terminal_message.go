package main

import (
	_ "embed"
	"fmt"
	"strings"
)

// The art is baked into the binary at build time, so it prints the same
// from any directory. Edit ascii.txt and re-run `make` to change it.
//
//go:embed ascii.txt
var art string

const (
	// outCols is how many terminal columns wide the picture is printed.
	outCols = 80
	// invert flips which parts are drawn: try it if the picture looks like a negative.
	invert = false
	// charAspect is how much taller a terminal cell is than it is wide.
	charAspect = 2.0
)

func main() {
	fmt.Println(toBraille(art, outCols))
}

// toBraille redraws ASCII art with Braille characters. Every Braille cell is
// a 2x4 grid of dots, so a small picture keeps far more detail than one
// letter per cell. Shades in between are kept with ordered dithering.
func toBraille(src string, cols int) string {
	img, w, h := densityGrid(src)

	// Braille dots are square on screen; work out how much source each covers.
	dotsW := cols * 2
	dotW := float64(w) / float64(dotsW) // in source columns
	dotH := dotW / charAspect           // in source rows
	dotsH := int(float64(h)/dotH + 0.5)
	rows := (dotsH + 3) / 4

	// Bits for each dot position (x, y) inside a Braille cell.
	bits := [2][4]rune{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}
	// 4x4 Bayer matrix, for dithering grey areas into dot patterns.
	bayer := [4][4]float64{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}

	var b strings.Builder
	for row := range rows {
		var line strings.Builder
		for col := range cols {
			var cell rune
			for dx := range 2 {
				for dy := range 4 {
					px, py := col*2+dx, row*4+dy
					v := boxAverage(img, w, h, float64(px)*dotW, float64(py)*dotH, dotW, dotH)
					if invert {
						v = 1 - v
					}
					if v > (bayer[py%4][px%4]+0.5)/16 {
						cell |= bits[dx][dy]
					}
				}
			}
			if cell == 0 {
				line.WriteRune(' ')
			} else {
				line.WriteRune(0x2800 + cell)
			}
		}
		b.WriteString(strings.TrimRight(line.String(), " ") + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// densityGrid turns each character into how much "ink" it has, from 0 to 1.
func densityGrid(src string) ([][]float64, int, int) {
	lines := strings.Split(strings.TrimRight(src, "\n"), "\n")
	w := 0
	for _, l := range lines {
		w = max(w, len([]rune(l)))
	}
	img := make([][]float64, len(lines))
	for y, l := range lines {
		img[y] = make([]float64, w)
		for x, r := range []rune(l) {
			img[y][x] = density(r)
		}
	}
	return img, w, len(lines)
}

// boxAverage is the average density of the source area a dot covers.
func boxAverage(img [][]float64, w, h int, x0, y0, bw, bh float64) float64 {
	xa, ya := int(x0), int(y0)
	xb, yb := max(xa+1, int(x0+bw)), max(ya+1, int(y0+bh))
	sum, n := 0.0, 0
	for y := ya; y < yb && y < h; y++ {
		for x := xa; x < xb && x < w; x++ {
			sum += img[y][x]
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func density(r rune) float64 {
	// The ramp most ASCII art converters use, lightest to darkest.
	const ramp = " .:-=+*#%@"
	if i := strings.IndexRune(ramp, r); i >= 0 {
		return float64(i) / float64(len(ramp)-1)
	}
	if r == ' ' {
		return 0
	}
	return 0.5
}
