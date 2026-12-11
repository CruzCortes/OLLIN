// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Scene: The Outbreak
//
// The painter's side of /world=virus: where the disease is, drawn into
// every frame over the globe and under the aircraft. It changes as the
// outbreak's time runs, so it is never part of the picture at rest.
//
// What is drawn where is the outbreak's own business (outbreak.Draw);
// this file only asks it about each screen cell's place and decides
// what on screen gives way. Empty land, the dots of the globe's grid and
// the relief are drawn over. The lines of the map (borders, coasts) keep
// their shape and take the outbreak's colour. Names, airports, fault
// lines, a marked place's outline, the data, city lights and the rubble
// of a scar stay as they are, and whatever /destruction is doing at that
// instant is drawn afterwards, over the outbreak.

package scene

import (
	"unicode"

	"github.com/CruzCortes/OLLIN/internal/globe"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
	"github.com/CruzCortes/OLLIN/internal/world/outbreak"
	"github.com/CruzCortes/OLLIN/internal/world/relief"
)

/**
 * OutbreakWith - Gives the painter the outbreak
 * @param state - The outbreak; nil draws none
 * @param tone - Where its tones start in the palette, which must hold
 *               outbreak.Palette() from this index on
 * @returns *Painter - The same painter, for chaining
 */
func (p *Painter) OutbreakWith(state *outbreak.State, tone uint8) *Painter {
	p.outbreak, p.outbreakTone = state, tone
	return p
}

// ShowOutbreak switches the outbreak's picture on or off in the frames
// that follow.
func (p *Painter) ShowOutbreak(on bool) { p.outbreakOn = on }

// OutbreakShown reports how many screen cells the last frame marked.
func (p *Painter) OutbreakShown() int { return p.outbreakShown }

/**
 * layOutbreak - Draws the outbreak into a frame
 *
 * Counts the cells it marks, for OutbreakShown. A blank cell gets the
 * outbreak's glyph only when its speck falls under the mark's fill, so
 * a lightly touched place is dotted; a line of the map is always tinted.
 *
 * @param f - Frame being painted, the size of the picture
 * @param pic - The held picture: its places, and the cells of the other
 *              layers, which are left alone
 */
func (p *Painter) layOutbreak(f *screen.Frame, pic *picture) {
	p.outbreakShown = 0
	if pic.places == nil {
		pic.places = placesOf(pic.view.globe, globe.NewUnprojector(pic.view.globe))
	}
	// What other layers and the data put there is theirs: fault lines,
	// airports, the outline of a marked place, the marks of a data set.
	if len(p.outbreakKeep) != len(f.Cells) {
		p.outbreakKeep = make([]bool, len(f.Cells))
	} else {
		clear(p.outbreakKeep)
	}
	keep := func(at int32) {
		if at >= 0 && int(at) < len(p.outbreakKeep) {
			p.outbreakKeep[at] = true
		}
	}
	for _, at := range pic.marked {
		keep(at)
	}
	for _, pn := range pic.pinned {
		keep(pn.at)
	}
	if p.data != nil {
		for _, dp := range pic.dataPins {
			keep(dp.at)
		}
	}

	for i := range f.Cells {
		c := &f.Cells[i]
		if p.outbreakKeep[i] {
			continue
		}
		empty := blank(c.R)
		if !empty && !tintable(c.R) {
			continue
		}
		lat := pic.places[2*i]
		if lat != lat { // NaN: off the globe
			continue
		}
		here, ok := p.outbreak.At(float64(lat), float64(pic.places[2*i+1]))
		if !ok {
			continue
		}
		mark, ok := outbreak.Draw(here)
		if !ok {
			continue
		}
		t := int(p.outbreakTone) + int(mark.Tone)
		if t >= len(p.palette) {
			continue
		}
		switch {
		case !empty:
			// A border or a coast keeps its shape and takes the colour:
			// the map shows through the disease.
			c.Style = p.palette[t]
			p.outbreakShown++
		case speck(i) < mark.Fill:
			*c = screen.Cell{R: mark.Glyph, Style: p.palette[t]}
			p.outbreakShown++
		}
	}
}

// blank reports whether a cell holds nothing the outbreak may not draw
// over: empty ground, a dot of the globe's grid, the relief.
func blank(r rune) bool {
	return r == 0 || r == ' ' || r == '·' || relief.IsMark(r)
}

// tintable reports whether something already drawn takes the outbreak's
// colour: the lines of the map. Names, codes, aircraft, airports, city
// lights, rubble, coloured-in data and the edge of the Earth keep theirs.
func tintable(r rune) bool {
	switch {
	case r == rimGlyph, unicode.IsLetter(r), unicode.IsDigit(r),
		aviation.IsMark(r), aviation.IsFlight(r),
		r == '.', r == ':', r == '*', r == '░', r == '▒', r == '▓':
		// (the last six: city lights and the ash and embers of a scar,
		// which share glyphs, and coloured-in data)
		return false
	}
	return true
}

// speck is a number from 0 up to 1 that belongs to a screen cell: the
// same every frame, and unlike its neighbours'. It is what makes a
// lightly touched place dotted and not a solid block.
func speck(i int) float64 {
	x := uint32(i) * 2654435761
	x ^= x >> 15
	x *= 2246822519
	x ^= x >> 13
	return float64(x>>8) / float64(1<<24)
}
