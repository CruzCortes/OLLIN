// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Scene: Airports
//
// The painter's side of the airports layer (/world=airports): handing
// the aviation domain a view to trace, and turning its marks into cells
// of the picture at rest. Which airports show at which zoom, and what
// they look like, is aviation's business (internal/world/aviation).

package scene

import (
	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/globe"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
	"github.com/CruzCortes/OLLIN/internal/world/relief"
)

/**
 * AirportsWith - Gives the painter the airports layer
 *
 * @param set - The airports
 * @param tone - Where their tones start in the palettes, which must hold
 *               aviation.Palette() from this index on
 * @returns *Painter - The painter, for chaining
 */
func (p *Painter) AirportsWith(set *aviation.Set, tone uint8) *Painter {
	p.airports, p.airTone = set, tone
	return p
}

// ShowAirports switches the airports layer on or off for the frames that
// follow, and says which of them to show: aviation.OnlyHubs, or "" for
// all.
func (p *Painter) ShowAirports(on bool, variant string) { p.showAirports, p.airVariant = on, variant }

// AirportsShown reports how many airports the held picture shows, by
// size (hubs, regional, local). All zero when the layer is off.
func (p *Painter) AirportsShown() [3]int {
	if p.held == nil {
		return [3]int{}
	}
	return p.held.airports
}

/**
 * traceAirports - Works out the airports layer's cells for a view
 *
 * Codes go only over blank cells, the globe's grid dots and the
 * elevation layer's marks: not over a border, a light, or what was
 * pinned before. Nothing goes on the rim.
 *
 * @param cfg - The view
 * @param hubsOnly - Leave out all but the largest airports
 * @param grid - The globe's glyphs, with the layers laid so far
 * @param pinned - The cells pinned so far (the fault lines)
 * @returns []pin - Those cells with the airports' and codes' added
 * @returns [3]int - How many airports were drawn, by aviation.Size
 */
func (p *Painter) traceAirports(cfg globe.Config, hubsOnly bool, grid [][]rune, pinned []pin) ([]pin, [3]int) {
	taken := make(map[int32]bool, len(pinned))
	for _, pn := range pinned {
		taken[pn.at] = true
	}
	lat, lon := globe.CenterCoord(cfg)
	var shown [3]int
	marks := p.airports.Trace(aviation.View{
		W: cfg.Width, H: cfg.Height,
		Point:    globe.NewProjector(cfg).Point,
		Centre:   geo.UnitVector(lat, lon),
		Reach:    globe.VisibleCap(cfg) + 0.05,
		Span:     globe.DegreesPerCell(cfg),
		HubsOnly: hubsOnly,
	}, func(x, y int) bool {
		r := grid[y][x]
		return (r == ' ' || r == '·' || relief.IsMark(r)) && !taken[int32(y*cfg.Width+x)]
	})

	for _, m := range marks {
		tone := int(p.airTone) + int(m.Tone)
		if tone >= len(p.palette) || m.X < 0 || m.Y < 0 || m.X >= cfg.Width || m.Y >= cfg.Height {
			continue
		}
		if grid[m.Y][m.X] == rimGlyph { // nothing is drawn on the edge of the Earth
			continue
		}
		if aviation.IsMark(m.Glyph) && int(m.Tone) < len(shown) {
			shown[m.Tone]++
		}
		pinned = append(pinned, pin{int32(m.Y*cfg.Width + m.X), screen.Cell{R: m.Glyph, Style: p.palette[tone]}})
	}
	return pinned, shown
}
