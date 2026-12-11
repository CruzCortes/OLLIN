// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Scene: Flights
//
// The painter's side of the flights layer (/world=flights). Flights
// move, so unlike the airports they are no part of the picture at rest:
// they are traced afresh into every frame, over the globe, its layers
// and the data, and under whatever is being destroyed. What an aircraft
// looks like is aviation's business (internal/world/aviation).

package scene

import (
	"github.com/CruzCortes/OLLIN/internal/globe"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
)

// flightShow is what the painter was last told about the flights.
type flightShow struct {
	on          bool
	flights     []aviation.Flight
	trackedOnly bool
	shown       int // how many aircraft the last frame drew
}

/**
 * ShowFlights - Sets the flights drawn in the frames that follow
 *
 * Needs the airports (AirportsWith): their palette holds the flights'
 * colours, and a tracked flight's way ahead ends at one.
 *
 * @param on - Whether the layer is on
 * @param flights - The flights at this instant; the slice is kept and
 *                  read at every frame until the next call
 * @param trackedOnly - Leave the world's traffic out
 */
func (p *Painter) ShowFlights(on bool, flights []aviation.Flight, trackedOnly bool) {
	p.flight.on, p.flight.flights, p.flight.trackedOnly = on, flights, trackedOnly
	if !on {
		p.flight.shown = 0
	}
}

// FlightsShown reports how many aircraft the last frame drew.
func (p *Painter) FlightsShown() int { return p.flight.shown }

/**
 * layFlights - Draws the flights into a frame
 *
 * Aircraft and the names of tracked flights go over anything but the
 * rim. The dots of a tracked flight's way ahead go only into fillable
 * cells that hold no aircraft.
 *
 * @param f - Frame being painted, the size of the view
 * @param cfg - The view the held picture was built for
 */
func (p *Painter) layFlights(f *screen.Frame, cfg globe.Config) {
	marks, shown := p.airports.TraceFlights(aviation.FlightView{
		W: cfg.Width, H: cfg.Height,
		Point:       globe.NewProjector(cfg).Point,
		Span:        globe.DegreesPerCell(cfg),
		TrackedOnly: p.flight.trackedOnly,
	}, p.flight.flights)
	p.flight.shown = shown

	for _, m := range marks {
		tone := int(p.airTone) + int(m.Tone)
		if tone >= len(p.palette) || m.X < 0 || m.Y < 0 || m.X >= f.W || m.Y >= f.H {
			continue
		}
		c := &f.Cells[m.Y*f.W+m.X]
		switch {
		case c.R == rimGlyph:
			// Nothing is drawn on the edge of the Earth.
		case m.Tone == aviation.ToneRoute && !(fillable(c.R) || aviation.IsFlight(c.R)):
			// The way ahead gives way to borders, lines, names and airports.
		case m.Tone == aviation.ToneRoute && aviation.IsFlight(c.R):
			// ...and to other aircraft.
		default:
			*c = screen.Cell{R: m.Glyph, Style: p.palette[tone]}
		}
	}
}
