// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Overlay Compositor: tests
//
// Elements painted over a stand-in globe: the order, what shows through,
// colours, and clipping at the edges.

package overlay

import (
	"strings"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/charmbracelet/lipgloss"
)

// makeGrid is a grid of one rune, to stand for the globe.
func makeGrid(w, h int, r rune) [][]rune {
	g := make([][]rune, h)
	for y := range g {
		g[y] = make([]rune, w)
		for x := range g[y] {
			g[y][x] = r
		}
	}
	return g
}

// compose paints a stand-in globe (every cell of grid, in one colour) and
// then the elements over it.
func compose(w, h int, grid [][]rune, elems ...Element) *screen.Frame {
	styles := screen.NewStyles()
	f := screen.NewFrame(styles, w, h)
	globe := Foreground(styles, "#536378")
	for y, row := range grid {
		for x, r := range row {
			f.Set(x, y, r, globe)
		}
	}
	Draw(f, elems)
	return f
}

// TestComposeLayers checks the painting order: the globe at the back, with
// a solid box and a line of text each painted over it and the globe still
// showing on either side of them. The frame keeps its size.
func TestComposeLayers(t *testing.T) {
	const w, h = 40, 12
	box := NewSolidBox(25, 1, lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Render("hi"))
	text := NewText(2, 6, "#FFFFFF", []string{"OLLIN"})

	rows := compose(w, h, makeGrid(w, h, '.'), box, text).Text()

	if len(rows) != h {
		t.Fatalf("%d rows, want %d", len(rows), h)
	}
	for i, row := range rows {
		if n := len([]rune(row)); n != w {
			t.Errorf("row %d is %d cells wide, want %d", i, n, w)
		}
	}
	if got := string([]rune(rows[2])[24:30]); got != ".│hi│." {
		t.Errorf("box row = %q, want the box over the globe (\".│hi│.\")", got)
	}
	if got := string([]rune(rows[6])[0:9]); got != "..OLLIN.." {
		t.Errorf("text row starts %q, want \"..OLLIN..\"", got)
	}
}

// TestTransparentShowsGlobe verifies spaces in transparent text reveal the
// globe rune underneath while glyphs occlude it.
func TestTransparentShowsGlobe(t *testing.T) {
	const w, h = 10, 1
	// "A B" — the space in the middle should reveal the globe '#'.
	text := NewText(0, 0, "#FFFFFF", []string{"A B"})
	row := compose(w, h, makeGrid(w, h, '#'), text).Text()[0]

	if !strings.HasPrefix(row, "A#B#") {
		t.Errorf("row = %q, want glyphs placed and the space showing the globe (\"A#B#...\")", row)
	}
}

// TestSolidBoxPadsRaggedLines: a box line shorter than the box still covers
// the globe out to the box's right edge.
func TestSolidBoxPadsRaggedLines(t *testing.T) {
	const w, h = 12, 2
	box := NewSolidBox(2, 0, "long line\nab")
	rows := compose(w, h, makeGrid(w, h, '#'), box).Text()

	if rows[0] != "##long line#" {
		t.Errorf("row 0 = %q", rows[0])
	}
	if rows[1] != "##ab       #" {
		t.Errorf("row 1 = %q, want the short line padded to the box width", rows[1])
	}
}

// TestTextKeepsItsColourOverTheGlobe: a glyph of transparent text takes the
// text's colour; the globe cell showing through a space keeps the globe's.
func TestTextKeepsItsColourOverTheGlobe(t *testing.T) {
	f := compose(6, 1, makeGrid(6, 1, '#'), NewText(1, 0, "#FFFFFF", []string{"A B"}))

	white, globe := Foreground(f.Styles, "#FFFFFF"), Foreground(f.Styles, "#536378")
	if white == globe {
		t.Fatal("two different colours share a style")
	}
	for x, want := range []screen.Style{globe, white, globe, white, globe, globe} {
		if got := f.At(x, 0).Style; got != want {
			t.Errorf("cell %d has style %d, want %d", x, got, want)
		}
	}
}

// TestElementsClipAtTheEdges: elements partly or wholly off-screen are
// clipped, never a crash or a wrapped line.
func TestElementsClipAtTheEdges(t *testing.T) {
	const w, h = 8, 2
	rows := compose(w, h, makeGrid(w, h, '.'),
		NewSolidBox(6, 0, "wide box"),
		NewText(-2, 1, "#FFFFFF", []string{"abcdef"}),
		NewSolidBox(40, 40, "nowhere"),
	).Text()

	if rows[0] != "......wi" {
		t.Errorf("row 0 = %q, want the box clipped at the right edge", rows[0])
	}
	if rows[1] != "cdef...." {
		t.Errorf("row 1 = %q, want the text clipped at the left edge", rows[1])
	}
}
