// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Canvas
//
// What the focus view is drawn on: a sheet of dots, eight to a character
// cell (braille, two across and four down), with characters laid over
// them where words and frames go. A terminal cell is about twice as tall
// as it is wide, so the dots come out square: a line drawn at 45 degrees
// here is at 45 degrees on the glass.
//
// A cell has one colour, whatever is in it. Everything drawn carries a
// Tone, and a cell of dots takes the highest tone that touched it: the
// tones are numbered so that what matters more is higher (a ridge over
// the slope behind it, a frame over a ridge). A character laid over a
// cell sets its tone outright, and dots drawn there later do not change
// it.
//
// Behind the dots a cell may also carry a shade: a dark tint of its
// whole background, which is how the ground is given a surface (see
// ground.go). A data set's fills and the land at night use the same
// slot (data.go, night.go). The shades are kept dark so that the
// ground's contours read on them.

package iso

import "github.com/CruzCortes/OLLIN/internal/ui/screen"

// Tone is what a mark is, and so its colour. Higher wins a shared cell.
type Tone uint8

const (
	ToneNone   Tone = iota
	ToneGrid        // the lattice at rest, the mesh on the sea
	ToneFar         // ground a long way off, the mesh on the land
	ToneLow         // ground, by height: lowland
	ToneMid         //   upland
	ToneHigh        //   mountains
	ToneWater       // the shore: where land meets water
	ToneLine        // a layer's lines: the app's state lines
	TonePeak        // ridges against what is behind them, the highest ground
	ToneWarm        // the lattice lit, cooling; a ring after arrival, cooling
	ToneGlow        // the lattice lit; a ring after arrival, young
	ToneDim         // quiet words and frames
	ToneHUD         // words and frames
	ToneAccent      // the one that is picked out
	toneCount       // how many tones the view has of its own
)

// Palette is the colour of each tone, in order: the theme's blue-gray,
// white, gray and blue, and steps between them. No green.
func Palette() []string {
	return []string{
		ToneNone:   "#000000",
		ToneGrid:   "#26323E",
		ToneFar:    "#34434F",
		ToneLow:    "#4C6275",
		ToneMid:    "#6E8DA6",
		ToneHigh:   "#A9C0D2",
		ToneWater:  "#3F7F99",
		ToneLine:   "#888888",
		TonePeak:   "#FFFFFF",
		ToneWarm:   "#7FA8C4",
		ToneGlow:   "#D6F4FF",
		ToneDim:    "#888888",
		ToneHUD:    "#FFFFFF",
		ToneAccent: "#7FE0FF",
	}
}

// Shades is how many tints of background the ground's surface has, from
// the darkest (low, or turned from the light) to the lightest.
const Shades = 6

// ShadePalette is the colour of each shade, darkest first: dark steps of
// the theme's blue-gray.
func ShadePalette() []string {
	return []string{"#0B1218", "#101A22", "#16232D", "#1C2D39", "#233846", "#2A4352"}
}

// Looks is what the canvas is drawn in: a style for each tone on the
// terminal's own background, and for each tone on each background (see
// Colours for both lists).
type Looks struct {
	Tones  []screen.Style   // per tone
	Shaded [][]screen.Style // per background, per tone
}

// Canvas is the sheet. Dot coordinates run 0..2W-1 across and 0..4H-1
// down; cell coordinates 0..W-1 and 0..H-1.
type Canvas struct {
	W, H  int     // cells
	dots  []uint8 // per cell, which of its eight dots are lit
	tone  []Tone  // per cell, the highest tone that touched it
	glyph []rune  // per cell, a character laid over the dots; 0 = none
	// per cell, the background: 0 none, 1..Shades the land's shade, above
	// that a data colour's wash, then the land at night (see Colours)
	shade []uint8
}

// bit is the braille dot at (x, y) within a cell.
var bit = [4][2]uint8{{0x01, 0x08}, {0x02, 0x10}, {0x04, 0x20}, {0x40, 0x80}}

// Reset clears the canvas and sizes it.
func (c *Canvas) Reset(w, h int) {
	n := max(w, 0) * max(h, 0)
	if cap(c.dots) < n {
		c.dots, c.tone, c.glyph = make([]uint8, n), make([]Tone, n), make([]rune, n)
		c.shade = make([]uint8, n)
	}
	c.W, c.H = w, h
	c.dots, c.tone, c.glyph, c.shade = c.dots[:n], c.tone[:n], c.glyph[:n], c.shade[:n]
	clear(c.shade)
	clear(c.dots)
	clear(c.tone)
	clear(c.glyph)
}

// DotsW is the canvas's width in dots: two to a cell.
func (c *Canvas) DotsW() int { return c.W * 2 }

// DotsH is its height in dots: four to a cell.
func (c *Canvas) DotsH() int { return c.H * 4 }

// Dot lights one dot.
func (c *Canvas) Dot(x, y int, t Tone) {
	if x < 0 || y < 0 || x >= c.W*2 || y >= c.H*4 {
		return
	}
	i := (y/4)*c.W + x/2
	c.dots[i] |= bit[y%4][x%2]
	// A cell with a word in it keeps the word's tone: a line passing
	// under a name must not recolour the name.
	if t > c.tone[i] && c.glyph[i] == 0 {
		c.tone[i] = t
	}
}

// Line lights the dots from one point to another, a step across or down
// at a time. A line very much longer than the canvas is not drawn at all.
func (c *Canvas) Line(x0, y0, x1, y1 int, t Tone) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	// Longer than four times the canvas's width and height together:
	// most of it is off the canvas, and it is not worth the walk.
	if dx-dy > 4*(c.W*2+c.H*4) {
		return
	}
	for e := dx + dy; ; {
		c.Dot(x0, y0, t)
		if x0 == x1 && y0 == y1 {
			return
		}
		if e2 := 2 * e; e2 >= dy {
			e += dy
			x0 += sx
		} else {
			e += dx
			y0 += sy
		}
	}
}

// Put lays a character over a cell, which takes the character's tone.
func (c *Canvas) Put(x, y int, r rune, t Tone) {
	if x < 0 || y < 0 || x >= c.W || y >= c.H {
		return
	}
	i := y*c.W + x
	c.glyph[i], c.tone[i] = r, t
}

// Text writes words along a row, from a cell rightwards.
func (c *Canvas) Text(x, y int, s string, t Tone) {
	for _, r := range s {
		c.Put(x, y, r, t)
		x++
	}
}

// Light is how bright a cell is, 0 to 1: how many of its dots are lit,
// weighed by its tone (the ground's brighter tones count for more). It is
// what the tracker looks at. The cell must be on the canvas.
func (c *Canvas) Light(x, y int) float64 {
	i := y*c.W + x
	if c.dots[i] == 0 {
		return 0
	}
	n := 0
	for d := c.dots[i]; d != 0; d &= d - 1 {
		n++
	}
	weight := 0.35
	switch c.tone[i] {
	case TonePeak:
		weight = 1
	case ToneHigh:
		weight = 0.8
	case ToneMid:
		weight = 0.55
	}
	return weight * float64(n) / 8
}

// Flush writes the canvas onto a frame: each cell's character or dots in
// the style of its tone, on its shade where it has one. The frame must be
// at least the canvas's size, and looks must hold a style for every tone
// and shade used.
func (c *Canvas) Flush(f *screen.Frame, looks Looks) {
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			i := y*c.W + x
			styles := looks.Tones
			if s := int(c.shade[i]); s > 0 && s <= len(looks.Shaded) {
				styles = looks.Shaded[s-1]
			}
			switch {
			case c.glyph[i] != 0:
				f.Set(x, y, c.glyph[i], styles[c.tone[i]])
			case c.dots[i] != 0:
				f.Set(x, y, rune(0x2800)+rune(c.dots[i]), styles[c.tone[i]])
			default:
				f.Set(x, y, ' ', styles[ToneNone])
			}
		}
	}
}

// abs is a whole number without its sign.
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
