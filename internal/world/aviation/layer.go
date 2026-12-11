// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Airports Layer
//
// The airports as a world layer (/world=airports): a mark where each one
// is, and its three-letter code beside it once the view is close enough
// to read them.
//
//     ◉   a hub                  always shown              theme blue
//     ○   a regional airport     from a country-wide view  steel blue
//     ◦   a local airport        from a state-wide view    slate blue
//
// There are thousands, so the smaller ones wait for the view to come
// close: from far out they would be a smear over Europe and the United
// States. Where two airports fall on one screen cell the bigger is drawn.
//
// The marks are none of the ones the map itself is drawn with (city
// lights . : *, the globe's ▪ · •, the land's , ; ^ ▲). Two things that
// come and go share a ring with the regional airport: the data layer's
// ring and an earthquake's epicentre. Those are told apart by colour.
//
// This file knows where airports are and how to trace them onto a screen
// it is given a projection for. It knows nothing of colours beyond the
// tones it names.

package aviation

import (
	"math"
	"strconv"

	world "github.com/CruzCortes/OLLIN/internal/world/core"
)

// ID is the layer's canonical name.
const ID = "airports"

// OnlyHubs is the layer's variant: the large airports and nothing else.
const OnlyHubs = "hubs"

// Tones the layer paints in, one per size; the caller places them in its
// palette.
const (
	ToneHub uint8 = iota
	ToneRegional
	ToneLocal
)

/**
 * Palette - The colours behind the tones
 * @returns []string - Hex colours indexed by tone: the airports', then
 *                     the flights'
 */
func Palette() []string {
	return append([]string{
		ToneHub:      "#7FE0FF", // theme blue
		ToneRegional: "#5FA9CC", // steel blue
		ToneLocal:    "#4C7A96", // slate blue
	}, flightColours...) // the flights' tones follow (flightlayer.go)
}

// The mark for each size.
var glyphs = [sizes]rune{Hub: '◉', Regional: '○', Local: '◦'}

// IsMark reports whether a glyph is one this layer draws.
func IsMark(r rune) bool { return r == '◉' || r == '○' || r == '◦' }

// How close the view must be before each size is drawn, and before it is
// labelled with its code, in degrees of ground per screen column.
var (
	shownWithin = [sizes]float64{Hub: math.Inf(1), Regional: 0.9, Local: 0.35}
	namedWithin = [sizes]float64{Hub: 0.5, Regional: 0.2, Local: 0.1}
)

// maxLabels is how many codes one view carries.
const maxLabels = 60

// crowdedBeyond is the view from which marks are thinned, in degrees per
// screen column: farther out than this, an airport is left out when the
// cell to its left or right already holds one, so Europe and the eastern
// United States read as airports and not as a solid bar. The flights
// layer thins its traffic from the same view (flightlayer.go).
const crowdedBeyond = 1.2

// Layer is the layer's descriptor for the world layer set.
func (s *Set) Layer() world.Layer {
	return world.Layer{
		ID:      ID,
		Aliases: []string{"airport", "air", "apt", "aviation"},
		Title:   "Airports",
		Description: "Airports with airline flights: ◉ hubs; ○ regional and ◦ local ones " +
			"once you zoom in, then their three-letter codes.",
		Variants: []world.Variant{
			{Name: OnlyHubs, Aliases: []string{"hub", "large", "main", "major"}, Title: "hubs only"},
		},
		Status: func() string {
			return strconv.Itoa(s.Len()) + " airports, " + strconv.Itoa(s.Count(Hub)) + " of them hubs"
		},
	}
}

// View is what tracing needs to know about the screen.
type View struct {
	W, H int
	// Point maps a place to a screen cell, which may lie off screen;
	// front is false when the place is on the far side of the Earth.
	Point func(v [3]float64) (x, y int, front bool)
	// Centre is the place in the middle of the view and Reach how far
	// from it anything on screen can be, radians.
	Centre [3]float64
	Reach  float64
	// Span is the degrees of ground one screen column covers: it decides
	// which sizes are drawn and which are labelled.
	Span float64
	// HubsOnly leaves everything but the hubs out, however close.
	HubsOnly bool
}

// Mark is one cell of the traced layer.
type Mark struct {
	X, Y  int
	Glyph rune
	Tone  uint8
}

/**
 * Trace - Draws the airports for a view
 *
 * @param v - The view
 * @param free - Reports whether a cell is empty of everything else, for
 *               placing codes; nil = everywhere
 * @returns []Mark - Cells to draw: the airports, then their codes. A
 *                   mark's Tone is its airport's Size.
 */
func (s *Set) Trace(v View, free func(x, y int) bool) []Mark {
	if v.W <= 0 || v.H <= 0 || v.Point == nil {
		return nil
	}
	// What holds each cell: 0 = nothing, 1 + position in s.all = an
	// airport, taken = a letter of a code.
	const taken = -1
	held := make([]int, v.W*v.H)
	limit := math.Cos(math.Min(v.Reach, math.Pi))

	var order []int // cells holding an airport, biggest airports first
	for i := range s.all {
		a := &s.all[i]
		if v.Span > shownWithin[a.Size] || (v.HubsOnly && a.Size != Hub) {
			break // sorted by size: nothing after shows either
		}
		if dot(a.at, v.Centre) < limit {
			continue
		}
		x, y, front := v.Point(a.at)
		if !front || x < 0 || y < 0 || x >= v.W || y >= v.H {
			continue
		}
		c := y*v.W + x
		if v.Span > crowdedBeyond && ((x > 0 && held[c-1] != 0) || (x+1 < v.W && held[c+1] != 0)) {
			continue
		}
		if held[c] == 0 {
			held[c] = i + 1 // the list is biggest first: the first to claim a cell keeps it
			order = append(order, c)
		}
	}

	marks := make([]Mark, 0, len(order))
	for _, c := range order {
		a := &s.all[held[c]-1]
		marks = append(marks, Mark{c % v.W, c / v.W, glyphs[a.Size], uint8(a.Size)})
	}

	// Codes: to the right of the mark, else to its left, else centred
	// under or over it; never over an airport, another code or anything
	// else, and never touching another code, so two never read as one.
	letter := func(x, y int) bool { return x >= 0 && x < v.W && held[y*v.W+x] == taken }
	labels := 0
	for _, c := range order {
		if labels >= maxLabels {
			break
		}
		a := &s.all[held[c]-1]
		if v.Span > namedWithin[a.Size] {
			break // biggest first: nothing after is named either
		}
		x, y, n := c%v.W, c/v.W, len(a.IATA)
		for _, at := range [4][2]int{{x + 1, y}, {x - n, y}, {x - n/2, y + 1}, {x - n/2, y - 1}} {
			x0, y0 := at[0], at[1]
			if x0 < 0 || x0+n > v.W || y0 < 0 || y0 >= v.H {
				continue
			}
			ok := !letter(x0-1, y0) && !letter(x0+n, y0)
			for k := 0; k < n && ok; k++ {
				ok = held[y0*v.W+x0+k] == 0 && (free == nil || free(x0+k, y0))
			}
			if !ok {
				continue
			}
			for k, r := range a.IATA {
				held[y0*v.W+x0+k] = taken
				marks = append(marks, Mark{x0 + k, y0, r, uint8(a.Size)})
			}
			labels++
			break
		}
	}
	return marks
}
