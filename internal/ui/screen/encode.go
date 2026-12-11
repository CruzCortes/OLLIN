// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Screen Diff Encoder
//
// Turns "the screen shows frame A, make it show frame B" into the fewest
// bytes that do it. This is where OLLIN's rendering cost is decided: a
// terminal is slow at exactly one thing — parsing what it is sent — so the
// job is to send less.
//
//   * Only cells that differ are written. An animation that changes a
//     hundred lights sends a hundred cells, not the whole screen.
//   * The cursor is moved over cells that did not change (a relative move
//     within a row, an absolute one between rows). A gap of up to three
//     unchanged cells in the current look is simply written again: that is
//     shorter than the escape code for jumping it.
//   * A look is only sent when it changes, and switching from one plain
//     text colour to another sends just the new colour, with no reset.
//   * A blank never causes a change of text colour: a space looks the
//     same in every text colour. (Leaving a look with a background or an
//     attribute still takes a reset, since those do show on a blank.)
//   * A row can be written ONE COLOUR AT A TIME instead of left to right.
//     A row of city lights alternates between a handful of colours dozens
//     of times; left to right, every alternation costs a colour code of
//     about 18 bytes. Written one colour at a time, each colour is sent
//     once and the cursor hops over the cells of the other colours, about
//     4 bytes a hop. Which order is shorter depends on the row, so a row
//     whose changed cells use more than one look (and no more than
//     maxPasses) is encoded both ways and the shorter one is kept.
//   * The whole update is wrapped in "synchronized output" (terminal mode
//     2026), so a terminal that supports it shows the frame in one piece
//     instead of tearing halfway through. Terminals that do not support it
//     ignore the wrapper.
//
// encode is a pure function, which is what makes it testable: the tests
// replay its output into a reference terminal (screentest) and require the
// result to equal frame B, for thousands of random frame pairs.

package screen

import (
	"strconv"
	"unicode/utf8"
)

const (
	sgrReset    = "\x1b[0m"     // back to the default look
	clearScreen = "\x1b[2J"     // blank every cell; the cursor stays put
	syncBegin   = "\x1b[?2026h" // start of a synchronized update
	syncEnd     = "\x1b[?2026l" // end of it: the terminal shows the result

	// rewriteGap is the longest run of cells that is written again rather
	// than jumped: at one byte each (a blank, an ASCII glyph) that is never
	// longer than the escape code. The run is counted in cells, not bytes.
	rewriteGap = 3

	// maxPasses bounds how many looks the changed cells of a row may use
	// and still be tried one look at a time.
	maxPasses = 32
)

// blank reports whether the cell is an empty cell in the default look.
func (c Cell) blank() bool { return c.R == ' ' && c.Style == 0 && !c.Wide }

// pen is the encoder's knowledge of the terminal as it writes: the bytes
// so far, where the cursor is, and which look is switched on.
type pen struct {
	buf    []byte
	cx, cy int   // cursor cell; -1 = not known
	cur    Style // look the terminal is writing in
}

// encoder holds what one diff needs, and the scratch memory it reuses from
// row to row and frame to frame.
type encoder struct {
	seqs  []string // escape sequence per style
	plain []bool   // style changes only the text colour

	targets []int32 // columns of the current row that must be written
	order   []Style // looks among them, in order of first appearance
	a, b    []byte  // the row encoded each way
}

/**
 * Diff - The bytes that turn a terminal showing prev into one showing next
 *
 * This is exactly what a Screen would write for that step, as a pure
 * function: for measuring what a frame costs, and for tests. (A Screen's
 * very first write also carries the terminal modes; those are not part of
 * a diff.)
 *
 * @param prev - What the terminal shows; nil for a blank or unknown screen
 * @param next - What it should show
 * @returns []byte - Empty when the two frames are the same
 */
func Diff(prev, next *Frame) []byte {
	var e encoder
	return e.encode(nil, prev, next, false)
}

/**
 * encode - Appends the bytes that turn the screen from prev into next
 *
 * The repaint is from scratch whenever prev is nil or its size differs from
 * next's, whatever full says. A repaint from scratch always sends at least
 * the reset and the clear. The update assumes the terminal is in the
 * default look when it starts, and leaves it there.
 *
 * @param buf - Buffer to append to (reused between frames)
 * @param prev - What the terminal currently shows; nil if unknown
 * @param next - What it should show
 * @param full - Repaint from scratch even if prev is known (after a resize)
 * @returns []byte - buf, extended. Nothing is appended when no cell differs
 *                   and the repaint is not from scratch.
 */
func (e *encoder) encode(buf []byte, prev, next *Frame, full bool) []byte {
	if prev == nil || prev.W != next.W || prev.H != next.H {
		full = true
	}
	e.seqs, e.plain = next.Styles.table()

	start := len(buf)
	buf = append(buf, syncBegin...)
	body := len(buf)

	if full {
		// Start from a blank screen; from here on, "unchanged" means blank.
		buf = append(buf, sgrReset...)
		buf = append(buf, clearScreen...)
	}

	p := pen{buf: buf, cx: -1, cy: -1}
	for y := 0; y < next.H; y++ {
		row := next.Cells[y*next.W : (y+1)*next.W]
		var old []Cell
		if !full {
			old = prev.Cells[y*prev.W : (y+1)*prev.W]
		}
		e.row(&p, y, row, old)
	}
	buf = p.buf

	if len(buf) == body {
		return buf[:start] // nothing changed: send nothing at all
	}
	if p.cur != 0 {
		buf = append(buf, sgrReset...)
	}
	if next.rest > 0 && p.cy != next.rest-1 {
		// Leave the cursor where the next frame is expected (see RestAt).
		buf = append(buf, "\x1b["...)
		buf = strconv.AppendInt(buf, int64(next.rest), 10)
		buf = append(buf, 'H')
	}
	return append(buf, syncEnd...)
}

/**
 * row - Appends whatever brings one row of the terminal up to date
 *
 * The changed cells are written left to right into one scratch buffer and,
 * when they use more than one look, one look at a time into another. The
 * shorter of the two is appended, and the pen takes up where it ended.
 *
 * @param p - The update so far; extended, cursor and look brought up to date
 * @param y - Row
 * @param row - The row as it should be
 * @param old - The row as the terminal shows it; nil when it is blank
 */
func (e *encoder) row(p *pen, y int, row, old []Cell) {
	// Which cells must be written, and in how many looks?
	e.targets, e.order = e.targets[:0], e.order[:0]
	erased := false // some cells only need blanking
	looks := 0
	for x, c := range row {
		was := Cell{R: ' '}
		if old != nil {
			was = old[x]
		}
		// The right half of a wide glyph is written with its left half.
		if c == was || c.R == 0 {
			continue
		}
		e.targets = append(e.targets, int32(x))
		if c.blank() {
			erased = true
			continue
		}
		known := false
		for _, s := range e.order {
			if s == c.Style {
				known = true
				break
			}
		}
		if !known {
			looks++
			if looks <= maxPasses {
				e.order = append(e.order, c.Style)
			}
		}
	}
	if len(e.targets) == 0 {
		return
	}

	// Left to right, switching look whenever the next cell needs another...
	a := pen{buf: e.a[:0], cx: p.cx, cy: p.cy, cur: p.cur}
	for _, x := range e.targets {
		e.put(&a, y, row, int(x))
	}
	e.a = a.buf
	best := a

	// ...or one look at a time, hopping over the cells of the others.
	// Whichever is shorter wins.
	if looks > 1 && looks <= maxPasses {
		b := pen{buf: e.b[:0], cx: p.cx, cy: p.cy, cur: p.cur}
		e.passes(&b, y, row, erased)
		e.b = b.buf
		if len(b.buf) < len(a.buf) {
			best = b
		}
	}

	p.buf = append(p.buf, best.buf...)
	p.cx, p.cy, p.cur = best.cx, best.cy, best.cur
}

/**
 * passes - Writes a row's changed cells one look at a time
 *
 * Cells that only need blanking look the same in every plain text colour,
 * so the first pass in such a colour takes them along; if the row has
 * none, they get a pass of their own at the end.
 *
 * @param p - Where to write; reads e.targets and e.order as row left them
 * @param y - Row
 * @param row - The row as it should be
 * @param erased - Some of the changed cells are plain blanks
 */
func (e *encoder) passes(p *pen, y int, row []Cell, erased bool) {
	sweeper := -1
	if erased {
		for i, s := range e.order {
			if e.plain[s] {
				sweeper = i
				break
			}
		}
	}
	for i, s := range e.order {
		for _, x := range e.targets {
			c := row[x]
			if c.blank() {
				if i == sweeper {
					e.put(p, y, row, int(x))
				}
			} else if c.Style == s {
				e.put(p, y, row, int(x))
			}
		}
	}
	if erased && sweeper < 0 {
		for _, x := range e.targets {
			if row[x].blank() {
				e.put(p, y, row, int(x))
			}
		}
	}
}

/**
 * put - Writes one cell
 *
 * Brings the cursor to column x of row y (by writing a short gap again, by
 * a move to the right, or by an absolute move), switches look if the cell
 * needs a different one, and writes the glyph.
 *
 * @param p - Where to write; its cursor ends just past the glyph
 * @param y - Row
 * @param row - The row as it should be
 * @param x - Column of the cell
 */
func (e *encoder) put(p *pen, y int, row []Cell, x int) {
	c := row[x]

	switch {
	case p.cy == y && p.cx == x:
		// Already there.
	case p.cy == y && p.cx < x && x-p.cx <= rewriteGap && e.rewritable(row[p.cx:x], p.cur):
		for _, g := range row[p.cx:x] {
			p.buf = utf8.AppendRune(p.buf, g.R)
		}
	case p.cy == y && p.cx < x:
		p.buf = append(p.buf, "\x1b["...)
		if n := x - p.cx; n > 1 {
			p.buf = strconv.AppendInt(p.buf, int64(n), 10)
		}
		p.buf = append(p.buf, 'C')
	default:
		p.buf = append(p.buf, "\x1b["...)
		p.buf = strconv.AppendInt(p.buf, int64(y+1), 10)
		p.buf = append(p.buf, ';')
		p.buf = strconv.AppendInt(p.buf, int64(x+1), 10)
		p.buf = append(p.buf, 'H')
	}
	p.cx, p.cy = x, y

	// A plain blank looks the same in any text colour, so it never forces
	// a switch.
	if c.Style != p.cur && !(c.blank() && e.plain[p.cur]) {
		switch {
		case c.Style == 0:
			p.buf = append(p.buf, sgrReset...)
		case p.cur == 0 || (e.plain[p.cur] && e.plain[c.Style]):
			p.buf = append(p.buf, e.seqs[c.Style]...)
		default:
			p.buf = append(p.buf, sgrReset...)
			p.buf = append(p.buf, e.seqs[c.Style]...)
		}
		p.cur = c.Style
	}

	p.buf = utf8.AppendRune(p.buf, c.R)
	p.cx++
	if c.Wide {
		p.cx++
	}
}

/**
 * rewritable - Reports whether a gap can be written again instead of jumped
 *
 * It can when every cell is a single-width glyph in the current look, or a
 * blank while a plain text colour is on. What is written is what the cell
 * should show, so this is right whether or not the cell had changed.
 *
 * @param gap - The cells between the cursor and the next cell to write
 * @param cur - Look the terminal is writing in
 * @returns bool - True when writing the gap's glyphs leaves it correct
 */
func (e *encoder) rewritable(gap []Cell, cur Style) bool {
	for _, g := range gap {
		if g.R == 0 || g.Wide {
			return false
		}
		if g.Style != cur && !(g.blank() && e.plain[cur]) {
			return false
		}
	}
	return true
}
