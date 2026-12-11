// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Reference Terminal
//
// A small terminal emulator for tests. It understands exactly the escape
// codes OLLIN's screen sends (cursor moves, colours and attributes, clear,
// private modes) and keeps the grid of cells a real terminal would be
// showing. Tests write the screen's output into it and then ask "what is
// on screen now?" — which is the only question that matters, and one that
// cannot be answered by reading escape codes by eye.
//
// It tracks what a look MEANS (which colour, bold or not), not the bytes
// that set it, so "red, then switch to blue" and "reset, then blue" count
// as the same blue — exactly as they are on a real screen.
//
// Test support only: nothing in the running program imports this.

package screentest

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// Look is the visible styling of a cell.
type Look struct {
	Fg, Bg string // colour as SGR parameters ("38;2;255;0;0", "31"); "" = default
	Attrs  string // attribute codes in effect, sorted, space-separated ("1" bold, "4" underline, ...)
}

// Cell is one cell of the emulated screen.
type Cell struct {
	R    rune // ' ' when blank; 0 for the right half of a wide glyph
	Look Look
}

// Terminal is the emulated terminal.
type Terminal struct {
	W, H  int
	Cells []Cell

	Modes    map[int]bool // private modes currently set (1049, 25, 2004, 2026)
	Frames   int          // completed synchronized updates
	Wrapped  int          // times output ran off the right edge (should stay 0)
	Unknown  []string     // CSI sequences that were not understood
	cx, cy   int
	look     Look
	leftover []byte // an escape sequence cut off at the end of a Write
}

// widths says how many cells a rune takes, as the screen counts them.
var widths = &runewidth.Condition{EastAsianWidth: false, StrictEmojiNeutral: true}

// New creates a blank terminal of the given size, its cursor shown and at
// the top left.
func New(w, h int) *Terminal {
	t := &Terminal{W: w, H: h, Modes: map[int]bool{25: true}}
	t.Cells = make([]Cell, w*h)
	t.clear()
	return t
}

// clear blanks every cell. The cursor and the look in effect are kept.
func (t *Terminal) clear() {
	for i := range t.Cells {
		t.Cells[i] = Cell{R: ' '}
	}
}

// At returns the cell at (x, y), which must be on the screen.
func (t *Terminal) At(x, y int) Cell { return t.Cells[y*t.W+x] }

// Text returns what the screen shows, one string per row.
func (t *Terminal) Text() []string {
	rows := make([]string, t.H)
	for y := 0; y < t.H; y++ {
		var b strings.Builder
		for _, c := range t.Cells[y*t.W : (y+1)*t.W] {
			if c.R != 0 {
				b.WriteRune(c.R)
			}
		}
		rows[y] = b.String()
	}
	return rows
}

// Write feeds terminal output to the emulator. An escape sequence or a
// UTF-8 character may be split across calls.
func (t *Terminal) Write(p []byte) (int, error) {
	data := append(t.leftover, p...)
	t.leftover = nil

	for i := 0; i < len(data); {
		if data[i] == 0x1b {
			n, complete := t.escape(data[i:])
			if !complete {
				t.leftover = append([]byte(nil), data[i:]...)
				break
			}
			i += n
			continue
		}
		if !utf8.FullRune(data[i:]) {
			t.leftover = append([]byte(nil), data[i:]...)
			break
		}
		r, size := utf8.DecodeRune(data[i:])
		i += size
		t.put(r)
	}
	return len(p), nil
}

// put writes one rune at the cursor and moves it on, wrapping (and counting
// the wrap) at the right edge. A carriage return or line feed only moves
// the cursor, without scrolling; zero-width runes are dropped.
func (t *Terminal) put(r rune) {
	switch r {
	case '\r':
		t.cx = 0
		return
	case '\n':
		if t.cy < t.H-1 {
			t.cy++
		}
		return
	}
	w := widths.RuneWidth(r)
	if w == 0 {
		return
	}
	if t.cx+w > t.W { // ran off the edge: a real terminal would wrap here
		t.Wrapped++
		t.cx = 0
		if t.cy < t.H-1 {
			t.cy++
		}
	}
	i := t.cy*t.W + t.cx
	// Overwriting half of a wide glyph blanks its other half.
	if t.Cells[i].R == 0 && t.cx > 0 {
		t.Cells[i-1] = Cell{R: ' '}
	}
	if i+1 < len(t.Cells) && t.Cells[i+1].R == 0 && t.cx+1 < t.W {
		t.Cells[i+1] = Cell{R: ' '}
	}
	t.Cells[i] = Cell{R: r, Look: t.look}
	if w == 2 {
		if t.cx+2 < t.W && t.Cells[i+2].R == 0 {
			t.Cells[i+2] = Cell{R: ' '}
		}
		t.Cells[i+1] = Cell{R: 0, Look: t.look}
	}
	t.cx += w
}

/**
 * escape - Handles one escape sequence at the start of data
 *
 * A CSI sequence is carried out, an OSC sequence is skipped, and any other
 * escape is taken to be two bytes long and skipped.
 *
 * @param data - Output starting at an ESC byte
 * @returns int - Bytes consumed; 0 when the sequence is not complete
 * @returns bool - False when the sequence is not complete yet
 */
func (t *Terminal) escape(data []byte) (int, bool) {
	if len(data) < 2 {
		return 0, false
	}
	switch data[1] {
	case '[':
		j := 2
		for j < len(data) && (data[j] < 0x40 || data[j] > 0x7e) {
			j++
		}
		if j >= len(data) {
			return 0, false
		}
		t.csi(string(data[2:j]), data[j])
		return j + 1, true
	case ']':
		for j := 2; j < len(data); j++ {
			if data[j] == 0x07 {
				return j + 1, true
			}
			if data[j] == 0x1b && j+1 < len(data) && data[j+1] == '\\' {
				return j + 2, true
			}
		}
		return 0, false
	default:
		return 2, true
	}
}

/**
 * csi - Carries out one control sequence
 *
 * Understood: private modes set or cleared (h, l), cursor position (H),
 * cursor right (C), clear the whole screen (2J) and SGR (m). Entering the
 * alternate screen (1049) blanks the cells, and closing an open
 * synchronized update (2026) counts one frame. Anything else is noted in
 * Unknown and has no effect.
 *
 * @param params - The bytes between "ESC [" and the final byte
 * @param final - The final byte, which names the command
 */
func (t *Terminal) csi(params string, final byte) {
	if strings.HasPrefix(params, "?") {
		if final == 'h' || final == 'l' {
			for _, p := range strings.Split(params[1:], ";") {
				mode, _ := strconv.Atoi(p)
				if mode == 2026 && t.Modes[2026] && final == 'l' {
					t.Frames++
				}
				if mode == 1049 && final == 'h' {
					t.clear()
				}
				t.Modes[mode] = final == 'h'
			}
			return
		}
		t.Unknown = append(t.Unknown, "CSI "+params+string(final))
		return
	}

	arg := func(i, def int) int {
		parts := strings.Split(params, ";")
		if i < len(parts) && parts[i] != "" {
			n, _ := strconv.Atoi(parts[i])
			return n
		}
		return def
	}
	switch final {
	case 'H':
		t.cy, t.cx = clamp(arg(0, 1)-1, t.H-1), clamp(arg(1, 1)-1, t.W-1)
	case 'C':
		t.cx = clamp(t.cx+arg(0, 1), t.W-1)
	case 'J':
		if arg(0, 0) == 2 {
			t.clear()
		} else {
			t.Unknown = append(t.Unknown, "CSI "+params+"J")
		}
	case 'm':
		t.look = ApplySGR(t.look, params)
	default:
		t.Unknown = append(t.Unknown, "CSI "+params+string(final))
	}
}

// clamp holds a value between 0 and hi.
func clamp(v, hi int) int {
	if v < 0 {
		return 0
	}
	if v > hi {
		return hi
	}
	return v
}

/**
 * LookOf - The look produced by a run of SGR sequences on a default screen
 *
 * @param seq - Escape sequences as stored in a screen.Styles table
 * @returns Look - What a cell written after them looks like
 */
func LookOf(seq string) Look {
	var l Look
	for seq != "" {
		i := strings.Index(seq, "\x1b[")
		if i < 0 {
			break
		}
		j := strings.IndexByte(seq[i:], 'm')
		if j < 0 {
			break
		}
		l = ApplySGR(l, seq[i+2:i+j])
		seq = seq[i+j+1:]
	}
	return l
}

/**
 * ApplySGR - Applies one SGR sequence's parameters to a look
 *
 * Handles reset (0 or no parameters), text and background colours (basic,
 * bright, 256-colour, true colour, and 39/49 for the defaults), attributes
 * 1 to 9 and the codes 21 to 29 that clear them. Other codes are ignored.
 *
 * @param l - Look in effect
 * @param params - The sequence's parameters, without "ESC [" and "m"
 * @returns Look - The look after the sequence
 */
func ApplySGR(l Look, params string) Look {
	if params == "" {
		return Look{}
	}
	parts := strings.Split(params, ";")
	attrs := map[string]bool{}
	for _, a := range strings.Fields(l.Attrs) {
		attrs[a] = true
	}
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		n, _ := strconv.Atoi(p)
		switch {
		case n == 0:
			l, attrs = Look{}, map[string]bool{}
		case n == 38 || n == 48:
			// Extended colour: 38;2;r;g;b or 38;5;n.
			take := 3
			if i+1 < len(parts) && parts[i+1] == "2" {
				take = 5
			}
			if i+take > len(parts) {
				take = len(parts) - i
			}
			spec := strings.Join(parts[i:i+take], ";")
			if n == 38 {
				l.Fg = spec
			} else {
				l.Bg = spec
			}
			i += take - 1
		case (n >= 30 && n <= 37) || (n >= 90 && n <= 97):
			l.Fg = p
		case n == 39:
			l.Fg = ""
		case (n >= 40 && n <= 47) || (n >= 100 && n <= 107):
			l.Bg = p
		case n == 49:
			l.Bg = ""
		case n >= 1 && n <= 9:
			attrs[p] = true
		case n >= 21 && n <= 29:
			// 22 clears bold and faint; the rest clear their own attribute.
			if n == 22 {
				delete(attrs, "1")
				delete(attrs, "2")
			} else {
				delete(attrs, strconv.Itoa(n-20))
			}
		}
	}
	var keys []string
	for _, k := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9"} {
		if attrs[k] {
			keys = append(keys, k)
		}
	}
	l.Attrs = strings.Join(keys, " ")
	return l
}

/**
 * Visible - Reports whether two cells look the same on screen
 *
 * The glyphs must match. A blank (or the right half of a wide glyph) shows
 * no text colour, so those are compared ignoring it, and ignoring their
 * attributes too unless one is underlined, reversed or struck through.
 *
 * @param a, b - The two cells
 * @returns bool - True when nobody could tell them apart
 */
func Visible(a, b Cell) bool {
	if a.R != b.R {
		return false
	}
	if a.R == ' ' || a.R == 0 {
		a.Look.Fg, b.Look.Fg = "", ""
		if !strings.ContainsAny(a.Look.Attrs+b.Look.Attrs, "479") {
			// No underline, reverse or strike-through: other attributes
			// (bold, italic...) do not show on a blank either.
			a.Look.Attrs, b.Look.Attrs = "", ""
		}
	}
	return a.Look == b.Look
}
