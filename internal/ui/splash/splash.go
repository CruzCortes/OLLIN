// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Splash Logo
//
// The title screen's logo: the mark, a ring with an equator and three
// spinning dashed circles, with the wordmark under it. Both are white.
//
//   THE MARK      Drawn in braille dots by arithmetic (mark.go), MarkRows
//                 rows tall. It never stops: its dashed circles turn for
//                 as long as the title screen is up.
//
//   THE WORDMARK  Block letters and a byline, from a text file
//                 (res/art/ascii/Title.txt), so it can be redrawn without
//                 touching code.
//
// Both are see-through: only their dots and characters are drawn, so the
// globe shows between the letters and through the mark.
//
// Round the logo and the globe the title screen carries instruments: a
// lattice, a dial, locks on countries and readouts (hud.go). Leaving
// the title screen has its own animation (leave.go, waves.go).
//
// When the screen is too short for both, or too narrow for the mark, the
// mark is left out and the wordmark shown alone.

package splash

import (
	"fmt"
	"strings"
	"time"

	"github.com/CruzCortes/OLLIN/internal/ui/overlay"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
)

// rgb is a colour: red, green, blue.
type rgb [3]uint8

// white is the colour of the mark and the wordmark.
var white = rgb{255, 255, 255}

// gap is the blank rows between the mark and the wordmark.
const gap = 1

// Logo is the wordmark, ready to draw under the mark.
type Logo struct {
	word       [][]rune
	wordW      int
	wordIndent int // columns of blank shared by every row of the wordmark

	rings *sheet // the sheet the waves are drawn on, kept from frame to frame
}

/**
 * New - Reads the wordmark; the mark needs no file
 *
 * @param word - Contents of res/art/ascii/Title.txt
 * @returns *Logo - The logo
 */
func New(word string) *Logo {
	l := &Logo{wordIndent: -1}
	for _, line := range strings.Split(strings.ReplaceAll(word, "\r", ""), "\n") {
		row := []rune(strings.TrimRight(line, " \t"))
		l.word = append(l.word, row)
		l.wordW = max(l.wordW, len(row))
		for i, r := range row {
			if r != ' ' {
				if l.wordIndent < 0 || i < l.wordIndent {
					l.wordIndent = i
				}
				break
			}
		}
	}
	for len(l.word) > 0 && len(l.word[len(l.word)-1]) == 0 {
		l.word = l.word[:len(l.word)-1]
	}
	l.wordIndent = max(l.wordIndent, 0)
	return l
}

/**
 * Element - The logo as something to draw over the globe
 *
 * @param width, height - The screen, in cells
 * @param elapsed - Time since the app started; it drives the mark's spin
 * @param opacity - 1 = full colour, 0 = gone; in between while it fades
 * @param reserve - Rows at the bottom of the screen to keep clear
 * @returns overlay.Element - Draws the mark (when it fits) and the wordmark
 */
func (l *Logo) Element(width, height int, elapsed time.Duration, opacity float64, reserve int) overlay.Element {
	e := element{logo: l, width: width, opacity: min(max(opacity, 0), 1), seconds: elapsed.Seconds()}
	total := len(l.word)
	if MarkRows+gap+len(l.word)+reserve <= height && markCols <= width {
		e.mark = true
		total += MarkRows + gap
	}
	e.y = max((height-total)/3, 0)
	return e
}

// element is the logo placed on a screen of one width, at one moment.
type element struct {
	logo    *Logo
	width   int
	y       int
	mark    bool    // false = the wordmark alone
	seconds float64 // how far into its spin the mark is
	opacity float64
}

// markX is the column of the mark's left edge.
func (e element) markX() int { return (e.width - markCols) / 2 }

// Draw paints the logo. Cells outside the frame are skipped.
func (e element) Draw(f *screen.Frame) {
	y := e.y
	if e.mark {
		if e.opacity > 0 {
			dotsAt(e.seconds).draw(f, e.markX(), y, ink(f, white, e.opacity))
		}
		y += MarkRows + gap
	}
	e.drawWord(f, y)
}

// drawWord paints the wordmark, centred, with its first row at y0.
func (e element) drawWord(f *screen.Frame, y0 int) {
	l := e.logo
	if e.opacity <= 0 {
		return
	}
	st := ink(f, white, e.opacity)
	x0 := (e.width-(l.wordW-l.wordIndent))/2 - l.wordIndent
	for i, row := range l.word {
		for x, r := range row {
			if r != ' ' {
				f.Set(x0+x, y0+i, r, st)
			}
		}
	}
}

// ink is the style for a colour at an opacity (0 = black, 1 = full).
func ink(f *screen.Frame, c rgb, opacity float64) screen.Style {
	return overlay.Foreground(f.Styles, fmt.Sprintf("#%02x%02x%02x",
		int(float64(c[0])*opacity), int(float64(c[1])*opacity), int(float64(c[2])*opacity)))
}
