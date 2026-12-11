// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Overlay Compositor
//
// Paints the floating UI on top of the globe.
//
// Everything is painted into a screen.Frame — a grid of cells — in order,
// back to front, exactly like layers of paint: the frame arrives holding
// the globe (internal/ui/scene), then each element goes over whatever is
// beneath it. Two element kinds exist:
//
//   - SolidBox        : an already-styled block (header, input, buttons,
//                       help panel). Covers the globe across its whole
//                       bounding box.
//   - TransparentText : plain text in one colour. Only its glyphs cover the
//                       globe; its spaces let the globe show through (the
//                       hint and status lines, the figures in the corner).
//
// Colours become styles here too (Foreground, OnBackground, Palette): the
// escape sequence for each is asked of lipgloss once and remembered.
// Nothing here writes to the terminal. Turning a frame into terminal
// output, and sending only what changed since the last frame, is the
// screen package's job.

package overlay

import (
	"strings"
	"sync"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/charmbracelet/lipgloss"
)

// Element is a positioned overlay item that paints itself onto a frame.
type Element interface {
	Draw(f *screen.Frame)
}

// ---------------------------------------------------------------------------
// SolidBox - covers the globe (header, input, buttons, text panel)
// ---------------------------------------------------------------------------

// SolidBox is an already-styled block that covers the globe across its
// whole bounding box.
type SolidBox struct {
	X, Y  int
	lines []string
	w     int
}

// NewSolidBox creates a solid element from a pre-rendered (styled) string.
func NewSolidBox(x, y int, rendered string) SolidBox {
	lines := strings.Split(rendered, "\n")
	return SolidBox{X: x, Y: y, lines: lines, w: Width(rendered)}
}

// Draw paints the box. Lines shorter than the box are padded with blanks so
// the globe never shows through a ragged right edge.
func (b SolidBox) Draw(f *screen.Frame) {
	for i, line := range b.lines {
		end := f.DrawANSI(b.X, b.Y+i, line)
		for x := end; x < b.X+b.w; x++ {
			f.Set(x, b.Y+i, ' ', 0)
		}
	}
}

// ---------------------------------------------------------------------------
// TransparentText - non-space glyphs occlude, spaces reveal the globe
// ---------------------------------------------------------------------------

// TransparentText is plain text in one colour; its spaces let the globe
// show through.
type TransparentText struct {
	X, Y  int
	lines []string
	color string
}

// NewText creates a transparent text element from plain (unstyled) lines.
func NewText(x, y int, color string, lines []string) TransparentText {
	return TransparentText{X: x, Y: y, lines: lines, color: color}
}

// Draw paints the text's glyphs and leaves everything else as it was.
func (t TransparentText) Draw(f *screen.Frame) {
	st := Foreground(f.Styles, t.color)
	for row, line := range t.lines {
		x := t.X
		for _, ch := range line {
			if ch == ' ' {
				x++
				continue
			}
			x += f.Set(x, t.Y+row, ch, st)
		}
	}
}

// ---------------------------------------------------------------------------
// Colours and painting
// ---------------------------------------------------------------------------

// foregrounds remembers the escape sequence lipgloss produces for each
// colour, so it is asked once per colour rather than once per frame.
var foregrounds sync.Map // hex colour -> escape sequence

/**
 * Foreground - The Style for plain text in one colour
 *
 * The escape sequence comes from lipgloss, which keeps its handling of
 * terminals without true colour (and of no colour at all).
 *
 * @param styles - The frame's style table
 * @param hex - Colour ("#536378")
 * @returns screen.Style - The style, interned in styles
 */
func Foreground(styles *screen.Styles, hex string) screen.Style {
	seq, ok := foregrounds.Load(hex)
	if !ok {
		const mark = "X"
		r := lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Render(mark)
		open := ""
		if at := strings.Index(r, mark); at > 0 {
			open = r[:at]
		}
		seq, _ = foregrounds.LoadOrStore(hex, open)
	}
	return styles.Intern(seq.(string))
}

// grounds remembers the escape sequence for each pair of text colour
// and background, as foregrounds does for a colour alone.
var grounds sync.Map // "fg on bg" -> escape sequence

/**
 * OnBackground - The Style for text in one colour on a background of another
 * @param styles - The frame's style table
 * @param fg, bg - Colours ("#536378")
 * @returns screen.Style - The style, interned in styles
 */
func OnBackground(styles *screen.Styles, fg, bg string) screen.Style {
	key := fg + " on " + bg
	seq, ok := grounds.Load(key)
	if !ok {
		const mark = "X"
		r := lipgloss.NewStyle().Foreground(lipgloss.Color(fg)).Background(lipgloss.Color(bg)).Render(mark)
		open := ""
		if at := strings.Index(r, mark); at > 0 {
			open = r[:at]
		}
		seq, _ = grounds.LoadOrStore(key, open)
	}
	return styles.Intern(seq.(string))
}

/**
 * Palette - Styles for a list of colours, in order
 * @param styles - The style table frames will use
 * @param hexes - Colours
 * @returns []screen.Style - Style per colour, same order
 */
func Palette(styles *screen.Styles, hexes []string) []screen.Style {
	out := make([]screen.Style, len(hexes))
	for i, h := range hexes {
		out[i] = Foreground(styles, h)
	}
	return out
}

/**
 * Draw - Paints the floating UI over whatever the frame already holds
 * @param f - Frame, normally already holding the globe (scene.Painter)
 * @param elems - Elements, painted back to front
 */
func Draw(f *screen.Frame, elems []Element) {
	for _, e := range elems {
		e.Draw(f)
	}
}

// Width is the width of the widest line of a rendered string, in cells.
func Width(s string) int {
	w := 0
	for _, ln := range strings.Split(s, "\n") {
		if l := lipgloss.Width(ln); l > w {
			w = l
		}
	}
	return w
}

// Height returns the number of lines in a rendered string.
func Height(s string) int {
	return len(strings.Split(s, "\n"))
}
