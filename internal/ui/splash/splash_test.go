// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Title Screen Logo: tests
//
// The mark and the wordmark as they are drawn: their shape, the spin,
// their colours, and what a short screen drops.

package splash

import (
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/res"
)

// styles is shared by every frame drawn, so two frames' styles can be
// compared.
var styles = screen.NewStyles()

// draw is a fresh frame with the logo on it, two rows kept clear below.
func draw(l *Logo, w, h int, elapsed time.Duration, opacity float64) *screen.Frame {
	f := screen.NewFrame(styles, w, h)
	l.Element(w, h, elapsed, opacity, 2).Draw(f)
	return f
}

// isBraille reports whether a rune is a braille cell with a dot lit.
func isBraille(r rune) bool { return r > blank && r <= 0x28FF }

// marked counts the braille cells in a frame and the columns they span.
func marked(f *screen.Frame) (n, width int) {
	lo, hi := f.W, -1
	for i, c := range f.Cells {
		if isBraille(c.R) {
			n++
			lo, hi = min(lo, i%f.W), max(hi, i%f.W)
		}
	}
	return n, max(hi-lo+1, 0)
}

// TestEmbeddedLogo: the mark is 28 rows of braille, twice as wide, and
// the wordmark is there.
func TestEmbeddedLogo(t *testing.T) {
	l := New(res.Title)
	if MarkRows != 28 || markCols != 56 {
		t.Errorf("the mark is %d x %d, want 56 x 28", markCols, MarkRows)
	}
	if len(l.word) < 6 || l.wordW < 30 {
		t.Errorf("the wordmark is %d x %d", l.wordW, len(l.word))
	}
}

// TestMarkShape: the ring reaches the top and bottom rows of its box,
// the equator runs the whole way across, and the right half, where the
// dashed circles sit, holds more dots than the left.
func TestMarkShape(t *testing.T) {
	d := dotsAt(0)
	row := func(j int) (n int) {
		for i := 0; i < d.w; i++ {
			if d.on[j*d.w+i] {
				n++
			}
		}
		return n
	}
	if row(0) == 0 || row(d.h-1) == 0 {
		t.Error("the ring does not reach the top and bottom rows")
	}
	if got := row(d.h / 2); got != d.w {
		t.Errorf("the equator lights %d of %d dots", got, d.w)
	}
	left, right := 0, 0
	for j := 0; j < d.h; j++ {
		for i := 0; i < d.w; i++ {
			if d.on[j*d.w+i] {
				if i < d.w/2 {
					left++
				} else {
					right++
				}
			}
		}
	}
	if right <= left {
		t.Errorf("%d dots on the right, %d on the left: the circles should sit to the right", right, left)
	}
}

// TestMarkSpins: the mark changes with time and comes back to where it
// began after a whole loop.
func TestMarkSpins(t *testing.T) {
	same := func(a, b dots) bool {
		for i := range a.on {
			if a.on[i] != b.on[i] {
				return false
			}
		}
		return true
	}
	if same(dotsAt(0), dotsAt(1)) {
		t.Error("the mark is the same a second later")
	}
	if !same(dotsAt(0.5), dotsAt(0.5+loopSeconds)) {
		t.Error("the mark is not back where it began after a loop")
	}
}

// TestWhite: the mark is braille, all one colour, the wordmark's; and
// fading changes it.
func TestWhite(t *testing.T) {
	l := New(res.Title)
	f := draw(l, 120, 50, 0, 1)
	var st screen.Style
	n := 0
	for _, c := range f.Cells {
		if c.R == 0 || c.R == ' ' {
			continue
		}
		if c.R == blank {
			t.Fatal("an empty braille cell was drawn")
		}
		if n == 0 {
			st = c.Style
		} else if c.Style != st {
			t.Fatal("the logo is not one colour throughout")
		}
		n++
	}
	if st != ink(f, white, 1) {
		t.Error("the logo is not white")
	}
	if got, _ := marked(f); got < 300 {
		t.Errorf("%d braille cells, want a whole mark", got)
	}
	faded := draw(l, 120, 50, 0, 0.5)
	for i, c := range faded.Cells {
		if c.R != 0 && c.R != ' ' && c.Style == f.Cells[i].Style {
			t.Fatal("fading did not change a colour")
		}
	}
}

// TestSeeThrough: only dots and characters are drawn; what is behind
// the mark's gaps and between the wordmark's letters stays.
func TestSeeThrough(t *testing.T) {
	l := New("█ █")
	f := screen.NewFrame(styles, 80, 40)
	for i := range f.Cells {
		f.Cells[i].R = 'x'
	}
	e := l.Element(80, 40, 0, 1, 0).(element)
	e.Draw(f)
	kept := 0
	for y := e.y; y < e.y+MarkRows; y++ {
		for x := e.markX(); x < e.markX()+markCols; x++ {
			if f.Cells[y*f.W+x].R == 'x' {
				kept++
			}
		}
	}
	if kept < markCols*MarkRows/3 {
		t.Errorf("only %d cells behind the mark were left alone", kept)
	}
	if !strings.Contains(strings.Join(f.Text(), "\n"), "x█x█x") {
		t.Error("the wordmark covers what is between its letters")
	}
}

// TestShortScreenDropsTheMark: without room for both (too short, or too
// narrow for the mark), the wordmark is shown alone.
func TestShortScreenDropsTheMark(t *testing.T) {
	l := New(res.Title)
	for _, c := range []struct {
		w, h int
		mark bool
	}{{120, 50, true}, {120, 24, false}, {markCols - 1, 50, false}} {
		f := draw(l, c.w, c.h, time.Second, 1)
		if n, _ := marked(f); (n > 0) != c.mark {
			t.Errorf("%d x %d: %d braille cells, mark wanted = %v", c.w, c.h, n, c.mark)
		}
		if !strings.Contains(strings.Join(f.Text(), "\n"), "███") {
			t.Errorf("%d x %d: no wordmark", c.w, c.h)
		}
	}
	draw(l, 3, 2, 0, 1) // far too small: must not panic
}
