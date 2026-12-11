// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Screen Diff Encoder: tests
//
// Frames encoded and played into the reference terminal: it must end up
// showing the frame. Also what an update costs: nothing when nothing
// changed, one colour code per colour, and the cursor left where asked.

package screen

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/ui/screen/screentest"
)

// looks are the styles random frames are painted with: plain text colours
// (true colour, 256-colour, basic), and looks with a background or
// attributes, which need a reset to leave.
func looks(s *Styles) []Style {
	return []Style{
		0,
		s.Intern("\x1b[38;2;83;99;120m"),
		s.Intern("\x1b[38;2;255;216;107m"),
		s.Intern("\x1b[38;5;221m"),
		s.Intern("\x1b[31m"),
		s.Intern("\x1b[1;38;2;255;255;255m"),
		s.Intern("\x1b[38;2;255;255;255;48;2;110;141;166m"),
		s.Intern("\x1b[4m\x1b[38;2;0;140;255m"),
	}
}

// glyphs are what random frames are painted with: blanks (most often),
// narrow symbols and letters, and two wide glyphs.
var glyphs = []rune{' ', ' ', ' ', '.', ':', '*', '▪', '·', '•', 'a', 'Z', '世', '界'}

// scramble repaints a share of a frame's cells at random.
func scramble(rng *rand.Rand, f *Frame, palette []Style, share float64) {
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			if rng.Float64() < share {
				f.Set(x, y, glyphs[rng.Intn(len(glyphs))], palette[rng.Intn(len(palette))])
			}
		}
	}
}

// clone is a new frame with the same size, styles and cells. The rest row
// (RestAt) is not carried over.
func clone(f *Frame) *Frame {
	c := NewFrame(f.Styles, f.W, f.H)
	copy(c.Cells, f.Cells)
	return c
}

// shows fails the test unless the terminal displays exactly the frame, and
// got there without wrapping a line or meeting a sequence it does not know.
func shows(t *testing.T, term *screentest.Terminal, f *Frame, what string) {
	t.Helper()
	if term.Wrapped != 0 {
		t.Fatalf("%s: output ran off the right edge %d times", what, term.Wrapped)
	}
	if len(term.Unknown) != 0 {
		t.Fatalf("%s: sent sequences the terminal does not know: %q", what, term.Unknown)
	}
	for y := 0; y < f.H; y++ {
		for x := 0; x < f.W; x++ {
			want := f.At(x, y)
			got := term.At(x, y)
			wantCell := screentest.Cell{R: want.R, Look: screentest.LookOf(f.Styles.Seq(want.Style))}
			if !screentest.Visible(got, wantCell) {
				t.Fatalf("%s: cell (%d,%d) shows %q %+v, want %q %+v",
					what, x, y, got.R, got.Look, wantCell.R, wantCell.Look)
			}
		}
	}
}

// TestEncodeReproducesFrames is the encoder's whole contract: whatever the
// screen showed before, after the update it shows the new frame — for
// sparse changes, dense changes, wide glyphs, every kind of look, and five
// frame sizes from 1x1 to 81x25, across 2000 random frame pairs, about one
// in 25 of them repainted from scratch.
func TestEncodeReproducesFrames(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for _, size := range [][2]int{{1, 1}, {2, 3}, {7, 4}, {40, 12}, {81, 25}} {
		w, h := size[0], size[1]
		styles := NewStyles()
		palette := looks(styles)
		term := screentest.New(w, h)

		var enc encoder // one encoder throughout, as a Screen has: its scratch memory is reused
		var prev *Frame
		next := NewFrame(styles, w, h)
		for step := 0; step < 400; step++ {
			share := []float64{0.01, 0.05, 0.3, 1}[rng.Intn(4)]
			scramble(rng, next, palette, share)

			full := prev == nil || rng.Intn(25) == 0
			term.Write(enc.encode(nil, prev, next, full))
			shows(t, term, next, fmt.Sprintf("%dx%d step %d (share %.2f, full %v)", w, h, step, share, full))

			prev = clone(next)
		}
	}
}

// TestEncodeNothingChanged: an identical frame sends no bytes at all — not
// even the synchronized-output wrapper.
func TestEncodeNothingChanged(t *testing.T) {
	styles := NewStyles()
	f := NewFrame(styles, 30, 8)
	scramble(rand.New(rand.NewSource(2)), f, looks(styles), 0.5)
	if out := Diff(f, clone(f)); len(out) != 0 {
		t.Errorf("identical frames produced %d bytes: %q", len(out), out)
	}
}

// TestEncodeSendsOnlyWhatChanged is the point of the whole package: the
// cost of an update follows what changed, not how big the screen is.
// Recolouring 100 cells of a 240x65 frame must take no more than a twentieth
// of the whole frame's bytes, and at most 40 bytes a cell.
func TestEncodeSendsOnlyWhatChanged(t *testing.T) {
	styles := NewStyles()
	palette := looks(styles)
	rng := rand.New(rand.NewSource(3))

	prev := NewFrame(styles, 240, 65)
	scramble(rng, prev, palette, 1)
	whole := len(Diff(nil, prev))

	// Change the colour of 100 cells scattered over the screen: lights
	// twinkling.
	next := clone(prev)
	for i := 0; i < 100; i++ {
		next.SetStyle(rng.Intn(next.W), rng.Intn(next.H), palette[2])
	}
	changed := len(Diff(prev, next))

	if changed > whole/20 {
		t.Errorf("changing 100 of %d cells sent %d bytes; a whole frame is %d", 240*65, changed, whole)
	}
	if perCell := changed / 100; perCell > 40 {
		t.Errorf("%d bytes per changed cell, want at most 40", perCell)
	}
}

// TestEncodeIsWrappedInSync: every update is one synchronized frame, and
// the look is back to default when it ends.
func TestEncodeIsWrappedInSync(t *testing.T) {
	styles := NewStyles()
	f := NewFrame(styles, 20, 4)
	f.Set(3, 1, '*', looks(styles)[2])

	out := string(Diff(nil, f))
	if !strings.HasPrefix(out, syncBegin) || !strings.HasSuffix(out, sgrReset+syncEnd) {
		t.Errorf("update is not wrapped as a synchronized frame ending in a reset: %q", out)
	}
	term := screentest.New(20, 4)
	term.Write([]byte(out))
	if term.Frames != 1 || term.Modes[2026] {
		t.Errorf("terminal saw %d complete frames, sync still open = %v", term.Frames, term.Modes[2026])
	}
}

// TestBlanksDoNotSwitchColour: the spaces between glyphs of one colour
// must not cost a colour change of their own.
func TestBlanksDoNotSwitchColour(t *testing.T) {
	styles := NewStyles()
	navy := styles.Intern("\x1b[38;2;38;51;82m")

	f := NewFrame(styles, 12, 1)
	f.Set(0, 0, '▪', navy)
	f.Set(2, 0, '▪', navy)
	f.Set(4, 0, '▪', navy)

	out := string(Diff(nil, f))
	if n := strings.Count(out, "\x1b[38;2;"); n != 1 {
		t.Errorf("%d colour changes in %q, want 1", n, out)
	}
	if !strings.Contains(out, "▪ ▪ ▪") {
		t.Errorf("the blanks between glyphs were not simply written: %q", out)
	}
}

// TestRowWrittenOneColourAtATime: a row that alternates between a few
// colours many times — a row of city lights — sends each colour once and
// hops between its cells, instead of a colour code at every alternation.
func TestRowWrittenOneColourAtATime(t *testing.T) {
	styles := NewStyles()
	ember := styles.Intern("\x1b[38;2;150;109;36m")
	amber := styles.Intern("\x1b[38;2;245;194;75m")
	gold := styles.Intern("\x1b[38;2;255;227;148m")

	f := NewFrame(styles, 120, 1)
	for x := 0; x < f.W; x++ {
		switch x % 3 {
		case 0:
			f.Set(x, 0, '.', ember)
		case 1:
			f.Set(x, 0, ':', amber)
		default:
			f.Set(x, 0, '*', gold)
		}
	}

	out := Diff(nil, f)
	if n := strings.Count(string(out), "\x1b[38;2;"); n != 3 {
		t.Errorf("%d colour codes for a row in 3 colours, want 3", n)
	}
	// Left to right this row needs 120 colour codes of ~19 bytes each.
	if len(out) > 120*19/2 {
		t.Errorf("row took %d bytes; left to right it would take about %d", len(out), 120*19)
	}

	term := screentest.New(f.W, f.H)
	term.Write(out)
	shows(t, term, f, "one colour at a time")
}

// TestLeftToRightWhenShorter: a row whose colours each form one run is
// already as short as it gets left to right; hopping back and forth would
// only add cursor moves, so it must not be used.
func TestLeftToRightWhenShorter(t *testing.T) {
	styles := NewStyles()
	navy := styles.Intern("\x1b[38;2;38;51;82m")
	amber := styles.Intern("\x1b[38;2;245;194;75m")

	f := NewFrame(styles, 40, 1)
	for x := 0; x < 20; x++ {
		f.Set(x, 0, '▪', navy)
	}
	for x := 20; x < 40; x++ {
		f.Set(x, 0, '*', amber)
	}

	out := string(Diff(nil, f))
	if n := strings.Count(out, "H"); n != 1 {
		t.Errorf("%d cursor positionings in %q, want 1 (the row start)", n, out)
	}
}

// TestCursorRestsWhereAsked: an update for a frame that names a rest row
// ends by moving the cursor to it, so a terminal that begins its redraw
// range at the cursor begins the next one there. A frame that changes
// nothing still sends nothing.
func TestCursorRestsWhereAsked(t *testing.T) {
	styles := NewStyles()
	prev := NewFrame(styles, 20, 10)
	next := NewFrame(styles, 20, 10)
	next.Set(3, 2, 'x', 0)
	next.RestAt(7)

	out := string(Diff(prev, next))
	if !strings.Contains(out, "\x1b[8H"+syncEnd) {
		t.Errorf("frame does not end by moving the cursor to row 8: %q", out)
	}

	same := NewFrame(styles, 20, 10)
	same.RestAt(7)
	if out := Diff(prev, same); len(out) != 0 {
		t.Errorf("an unchanged frame sent %q just to move the cursor", out)
	}
}
