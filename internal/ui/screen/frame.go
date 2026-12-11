// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Screen Frame
//
// One picture of the whole terminal, as a grid of cells: a glyph and a look
// per cell. Everything OLLIN shows — the globe, the world layers, the
// floating UI — is painted into a Frame, and the Screen works out what has
// to be sent to the terminal by comparing it with the frame before.
//
// A grid of cells (rather than a string full of escape codes) is what makes
// that comparison possible. It also makes one whole class of bug
// impossible: a row can never be the wrong width, because a row is not a
// string that has to be measured — it is exactly W cells.
//
// Painting clips to the grid, so callers never check bounds.

package screen

import (
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// Cell is one character cell of the terminal.
type Cell struct {
	R     rune  // the glyph; ' ' when blank; 0 for the right half of a wide glyph
	Style Style // its look
	Wide  bool  // the glyph is two cells wide and owns the next cell too
}

// Frame is a W x H grid of cells, stored row by row.
type Frame struct {
	W, H   int
	Cells  []Cell
	Styles *Styles

	rest int // row to leave the cursor on, plus one; 0 = wherever it ends up
}

/**
 * RestAt - Where to leave the (hidden) cursor once this frame is drawn
 *
 * The cursor is invisible, but where it sits is not free: a terminal that
 * redraws one range of rows per update (xterm.js, so VS Code) starts that
 * range at the row the cursor was resting on. A painter that knows which
 * rows its NEXT frame will touch says so here, and the next update's
 * range then covers those rows only.
 *
 * The cursor is only moved as part of an update: a frame that changes
 * nothing sends nothing, and the cursor stays where it was. Reset forgets
 * the row.
 *
 * @param y - Row to rest on; outside the frame = no preference
 */
func (f *Frame) RestAt(y int) {
	f.rest = 0
	if y >= 0 && y < f.H {
		f.rest = y + 1
	}
}

// widths measures glyphs the way the rest of OLLIN's layout does: symbols of
// "ambiguous" width (▪ · • °) are always one cell, whatever the locale.
var widths = &runewidth.Condition{EastAsianWidth: false, StrictEmojiNeutral: true}

// NewFrame creates a blank frame.
func NewFrame(styles *Styles, w, h int) *Frame {
	f := &Frame{Styles: styles}
	f.Reset(w, h)
	return f
}

// Reset blanks the frame and gives it a new size, reusing its memory.
func (f *Frame) Reset(w, h int) {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	f.W, f.H = w, h
	f.rest = 0
	n := w * h
	if cap(f.Cells) < n {
		f.Cells = make([]Cell, n)
	}
	f.Cells = f.Cells[:n]
	for i := range f.Cells {
		f.Cells[i] = Cell{R: ' '}
	}
}

// inside reports whether a cell is on the frame.
func (f *Frame) inside(x, y int) bool { return x >= 0 && y >= 0 && x < f.W && y < f.H }

// At returns the cell at (x, y), or a blank cell outside the grid.
func (f *Frame) At(x, y int) Cell {
	if !f.inside(x, y) {
		return Cell{R: ' '}
	}
	return f.Cells[y*f.W+x]
}

/**
 * Set - Paints one glyph
 *
 * A blank in a look that only sets the text colour is stored as a plain
 * blank: the two are indistinguishable on screen, and storing them the same
 * way means they also compare equal.
 *
 * A wide glyph cannot start in the last column; a blank is painted there
 * in its place.
 *
 * @param x, y - Cell (clipped to the grid)
 * @param r - Glyph; zero-width runes are ignored
 * @param st - Look
 * @returns int - How far to advance: the glyph's width (0, 1 or 2), also
 *                when it was clipped; 1 for a wide glyph in the last column
 */
func (f *Frame) Set(x, y int, r rune, st Style) int {
	w := widths.RuneWidth(r)
	if w == 0 {
		return 0
	}
	if !f.inside(x, y) {
		return w
	}
	if w == 2 && x == f.W-1 {
		r, w = ' ', 1 // a wide glyph cannot start in the last column
	}
	if r == ' ' && st != 0 && f.Styles.Plain(st) {
		st = 0
	}

	i := y*f.W + x
	f.release(i, x)
	if w == 2 {
		f.release(i+1, x+1)
		f.Cells[i] = Cell{R: r, Style: st, Wide: true}
		f.Cells[i+1] = Cell{R: 0, Style: st}
		return 2
	}
	f.Cells[i] = Cell{R: r, Style: st}
	return 1
}

// release frees cell i (column x) for overwriting: if it holds half of a
// wide glyph, the other half is blanked so no half-glyph is left behind.
func (f *Frame) release(i, x int) {
	c := f.Cells[i]
	if c.Wide && x+1 < f.W {
		f.Cells[i+1] = Cell{R: ' '}
	}
	if c.R == 0 && x > 0 {
		f.Cells[i-1] = Cell{R: ' '}
	}
}

// SetStyle changes the look of one cell, keeping its glyph. Unlike Set it
// leaves a blank's look as given and does not touch a wide glyph's other half.
func (f *Frame) SetStyle(x, y int, st Style) {
	if f.inside(x, y) {
		f.Cells[y*f.W+x].Style = st
	}
}

/**
 * DrawANSI - Paints one line of already-styled text
 *
 * This is how the floating UI gets onto the frame: its boxes are rendered
 * to strings by lipgloss, escape codes and all, and this reads those codes
 * back into cells. It understands SGR (colour/attribute) sequences; any
 * other escape sequence is skipped. Drawing stops at a newline, and a tab
 * is drawn as one blank. The line always starts in the default look.
 *
 * @param x, y - Where the line starts (may be off-grid; it is clipped)
 * @param s - Text with SGR escape sequences
 * @returns int - The column just past the last glyph, clipped or not
 */
func (f *Frame) DrawANSI(x, y int, s string) int {
	var (
		cur Style  // look in effect
		acc string // the sequences that built it since the last reset
	)
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i = f.escape(s, i, &cur, &acc)
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch r {
		case '\n':
			return x
		case '\t':
			r = ' '
		}
		x += f.Set(x, y, r, cur)
	}
	return x
}

/**
 * escape - Consumes the escape sequence starting at s[i]
 *
 * A look is the text of the SGR sequences that built it. A reset ("" or
 * "0") empties that text, a sequence that opens with "0;" replaces it with
 * what follows the reset, and any other SGR sequence is added to the end.
 * CSI sequences other than SGR and OSC sequences are skipped whole; any
 * other escape is taken to be two bytes long. A sequence cut off by the end
 * of the string takes the rest of it.
 *
 * @param s - The line being drawn
 * @param i - Index of the ESC byte
 * @param cur - Look in effect; updated by an SGR sequence
 * @param acc - Sequences that built cur since the last reset; updated with it
 * @returns int - Index just past the sequence
 */
func (f *Frame) escape(s string, i int, cur *Style, acc *string) int {
	if i+1 >= len(s) {
		return len(s)
	}
	switch s[i+1] {
	case '[': // CSI: parameters, then one final byte in @..~
		j := i + 2
		for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
			j++
		}
		if j >= len(s) {
			return len(s)
		}
		if s[j] == 'm' {
			params := s[i+2 : j]
			switch {
			case params == "" || params == "0":
				*acc = ""
			case strings.HasPrefix(params, "0;"):
				*acc = "\x1b[" + params[2:] + "m"
			default:
				*acc += s[i : j+1]
			}
			*cur = f.Styles.Intern(*acc)
		}
		return j + 1
	case ']': // OSC: runs to BEL or ESC \
		for j := i + 2; j < len(s); j++ {
			if s[j] == 0x07 {
				return j + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
		}
		return len(s)
	default:
		return i + 2
	}
}

// Text returns the frame's glyphs, one string per row, without any styling.
func (f *Frame) Text() []string {
	rows := make([]string, f.H)
	var b strings.Builder
	for y := 0; y < f.H; y++ {
		b.Reset()
		for _, c := range f.Cells[y*f.W : (y+1)*f.W] {
			if c.R != 0 {
				b.WriteRune(c.R)
			}
		}
		rows[y] = b.String()
	}
	return rows
}

/**
 * ANSI - The whole frame as one styled string, rows joined by newlines
 *
 * For a renderer that wants strings (a stock Bubble Tea program, a log, a
 * test). OLLIN's own Screen never uses it: it sends differences, not frames.
 * internal/tui returns it from View when it has no Screen. Every row
 * starts in the default look and ends in it.
 *
 * @returns string - H rows of W cells each, with SGR sequences
 */
func (f *Frame) ANSI() string {
	seqs, _ := f.Styles.table()
	var b strings.Builder
	for y := 0; y < f.H; y++ {
		if y > 0 {
			b.WriteByte('\n')
		}
		cur := Style(0)
		for _, c := range f.Cells[y*f.W : (y+1)*f.W] {
			if c.R == 0 {
				continue
			}
			if c.Style != cur {
				if cur != 0 {
					b.WriteString(sgrReset)
				}
				b.WriteString(seqs[c.Style])
				cur = c.Style
			}
			b.WriteRune(c.R)
		}
		if cur != 0 {
			b.WriteString(sgrReset)
		}
	}
	return b.String()
}
