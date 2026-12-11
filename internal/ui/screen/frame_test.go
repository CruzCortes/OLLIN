// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Screen Frame: tests
//
// Styled text read into cells and written back out, clipping, wide glyphs,
// blanks stored one way, and which looks count as a plain text colour.

package screen

import (
	"strings"
	"testing"
)

// TestDrawANSI: lipgloss-style output is read back into cells. Each glyph
// gets the look in effect, a reset returns to the default look, a look set
// after the reset is applied, and the column just past the text is returned.
func TestDrawANSI(t *testing.T) {
	styles := NewStyles()
	f := NewFrame(styles, 20, 2)

	end := f.DrawANSI(2, 0, "\x1b[1;38;2;255;255;255mHi\x1b[0m there \x1b[38;2;1;2;3mX\x1b[0m")
	if end != 2+len("Hi there X") {
		t.Errorf("DrawANSI returned column %d, want %d", end, 2+len("Hi there X"))
	}
	if got := f.Text()[0]; got != "  Hi there X        " {
		t.Errorf("row = %q", got)
	}
	bold := styles.Intern("\x1b[1;38;2;255;255;255m")
	if f.At(2, 0).Style != bold || f.At(3, 0).Style != bold {
		t.Error("styled glyphs did not get the look in effect")
	}
	if f.At(5, 0).Style != 0 {
		t.Error("the look survived a reset")
	}
	if f.At(11, 0).Style != styles.Intern("\x1b[38;2;1;2;3m") {
		t.Error("a second look was not applied")
	}
}

// TestDrawANSIClipsAndSkips: drawing off-grid is clipped, wide glyphs take
// two cells, non-SGR escape sequences are skipped rather than printed, and
// overwriting half of a wide glyph blanks the other half.
func TestDrawANSIClipsAndSkips(t *testing.T) {
	styles := NewStyles()
	f := NewFrame(styles, 6, 1)

	f.DrawANSI(-2, 0, "abcdefghij")
	if got := f.Text()[0]; got != "cdefgh" {
		t.Errorf("clipped row = %q, want \"cdefgh\"", got)
	}

	f.Reset(6, 1)
	f.DrawANSI(0, 0, "\x1b[2K\x1b]0;title\x07a世b")
	if got := f.Text()[0]; got != "a世b  " {
		t.Errorf("row = %q, want \"a世b  \"", got)
	}
	if !f.At(1, 0).Wide || f.At(2, 0).R != 0 || f.At(3, 0).R != 'b' {
		t.Error("a wide glyph did not take exactly two cells")
	}

	// Overwriting half of a wide glyph leaves no half-glyph behind.
	f.Set(2, 0, 'x', 0)
	if got := f.Text()[0]; got != "a xb  " {
		t.Errorf("after overwriting the right half: %q, want \"a xb  \"", got)
	}
}

// TestBlankInPlainColourIsPlainBlank: a space in a text colour is stored as
// a default blank, so frames that look identical compare identical.
func TestBlankInPlainColourIsPlainBlank(t *testing.T) {
	styles := NewStyles()
	f := NewFrame(styles, 4, 1)
	f.Set(0, 0, ' ', styles.Intern("\x1b[38;2;9;9;9m"))
	if f.At(0, 0) != (Cell{R: ' '}) {
		t.Errorf("coloured blank stored as %+v", f.At(0, 0))
	}
	// A background colour shows on a blank, so it must be kept.
	bg := styles.Intern("\x1b[48;2;9;9;9m")
	f.Set(1, 0, ' ', bg)
	if f.At(1, 0).Style != bg {
		t.Error("a blank lost its background colour")
	}
}

// TestANSIRoundTrip: the string form of a frame, read back, is the frame.
func TestANSIRoundTrip(t *testing.T) {
	styles := NewStyles()
	f := NewFrame(styles, 16, 2)
	f.DrawANSI(0, 0, "\x1b[38;2;83;99;120m▪▪ ·\x1b[0m \x1b[1;38;2;255;255;255;48;2;110;141;166m Tokyo \x1b[0m")
	f.DrawANSI(3, 1, "plain 世界")

	g := NewFrame(styles, 16, 2)
	for y, line := range strings.Split(f.ANSI(), "\n") {
		g.DrawANSI(0, y, line)
	}
	for i := range f.Cells {
		if f.Cells[i] != g.Cells[i] {
			t.Fatalf("cell %d: %+v became %+v after a round trip", i, f.Cells[i], g.Cells[i])
		}
	}
}

// TestForegroundOnly: only the empty sequence and a single sequence that
// sets nothing but the text colour count as plain; those are the looks that
// may follow one another with no reset.
func TestForegroundOnly(t *testing.T) {
	plain := []string{"", "\x1b[38;2;1;2;3m", "\x1b[38;5;221m", "\x1b[31m", "\x1b[97m"}
	other := []string{"\x1b[1m", "\x1b[48;2;1;2;3m", "\x1b[1;38;2;1;2;3m", "\x1b[38;2;1;2;3m\x1b[1m", "\x1b[38;2;1;2m", "text"}
	for _, s := range plain {
		if !foregroundOnly(s) {
			t.Errorf("%q should count as a plain text colour", s)
		}
	}
	for _, s := range other {
		if foregroundOnly(s) {
			t.Errorf("%q should not count as a plain text colour", s)
		}
	}
}
