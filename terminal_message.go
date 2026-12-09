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
	outCols = 45
	// invert flips which parts are drawn: try it if the picture looks like a negative.
	invert = false
	// charAspect is how much taller a terminal cell is than it is wide.
	charAspect = 2.0

	// sharpen boosts edges before dots are placed (0 = off, 1-2 is crisp).
	sharpen = 1.5
	// contrast pushes greys towards black or white (1 = unchanged).
	contrast = 1.4
)

// color is the RGB colour the picture is printed in.
var color = [3]int{185, 110, 255} // purple

func main() {
	fmt.Printf("\x1b[38;2;%d;%d;%dm%s\x1b[0m\n", color[0], color[1], color[2], toBraille(art, outCols))
}

// toBraille redraws ASCII art with Braille characters. Every Braille cell is
// a 2x4 grid of dots, so a small picture keeps far more detail than one
// letter per cell.
func toBraille(src string, cols int) string {
	img, w, h := densityGrid(src)

	// Braille dots are square on screen; work out how much source each covers.
	dotsW := cols * 2
	dotW := float64(w) / float64(dotsW) // in source columns
	dotH := dotW / charAspect           // in source rows
	rows := (int(float64(h)/dotH+0.5) + 3) / 4
	dotsH := rows * 4

	// 1. Shrink the source to one value per dot.
	dots := make([][]float64, dotsH)
	for y := range dots {
		dots[y] = make([]float64, dotsW)
		for x := range dots[y] {
			v := boxAverage(img, w, h, float64(x)*dotW, float64(y)*dotH, dotW, dotH)
			if invert {
				v = 1 - v
			}
			dots[y][x] = v
		}
	}

	// 2. Sharpen edges and boost contrast so lines survive the shrink.
	dots = unsharp(dots, sharpen)
	for y := range dots {
		for x := range dots[y] {
			dots[y][x] = clamp((dots[y][x]-0.5)*contrast + 0.5)
		}
	}

	// 3. Atkinson dithering: turns greys into dots while keeping edges crisp.
	atkinson(dots)

	// 4. Pack each 2x4 block of dots into one Braille character.
	bits := [2][4]rune{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}
	var b strings.Builder
	for row := range rows {
		var line strings.Builder
		for col := range cols {
			var cell rune
			for dx := range 2 {
				for dy := range 4 {
					if dots[row*4+dy][col*2+dx] > 0.5 {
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

// unsharp sharpens an image: it adds back the difference from a blurred copy.
func unsharp(img [][]float64, amount float64) [][]float64 {
	h, w := len(img), len(img[0])
	out := make([][]float64, h)
	for y := range out {
		out[y] = make([]float64, w)
		for x := range out[y] {
			sum, n := 0.0, 0
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if yy, xx := y+dy, x+dx; yy >= 0 && yy < h && xx >= 0 && xx < w {
						sum += img[yy][xx]
						n++
					}
				}
			}
			out[y][x] = clamp(img[y][x] + amount*(img[y][x]-sum/float64(n)))
		}
	}
	return out
}

// atkinson dithers the image in place to pure 0/1, spreading each dot's
// rounding error to its neighbours (only 3/4 of it, which keeps it crisp).
func atkinson(img [][]float64) {
	h, w := len(img), len(img[0])
	spread := [][2]int{{1, 0}, {2, 0}, {-1, 1}, {0, 1}, {1, 1}, {0, 2}}
	for y := range h {
		for x := range w {
			old := img[y][x]
			nv := 0.0
			if old > 0.5 {
				nv = 1
			}
			img[y][x] = nv
			e := (old - nv) / 8
			for _, d := range spread {
				if xx, yy := x+d[0], y+d[1]; xx >= 0 && xx < w && yy < h {
					img[yy][xx] += e
				}
			}
		}
	}
}

func clamp(v float64) float64 { return min(1, max(0, v)) }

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
