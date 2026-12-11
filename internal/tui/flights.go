// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// TUI: Flights
//
// The app's side of the air traffic: opening the flight source at
// start-up, applying what /flight asks for, and putting the flights
// into words for /look. The traffic itself, and what a flight is, live
// in internal/world/aviation.

package tui

import (
	"fmt"
	"os"
	"time"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/tools/airtools"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
	"github.com/CruzCortes/OLLIN/internal/world/census"
	"github.com/CruzCortes/OLLIN/internal/world/sky"
)

// flightBeat is how often the screen is redrawn while flights are
// showing: at the default pace an airliner crosses about a cell a second
// from far out, more when zoomed in.
const flightBeat = 200 * time.Millisecond

// catchment is how far around an airport the people who use it live, as
// an angle in degrees: about 65 km.
const catchment = 0.6

/**
 * openTraffic - Opens the flight source and the traffic over it
 *
 * The source is picked by the OLLIN_FLIGHT_SOURCE environment variable
 * (aviation.SourceEnv); OLLIN ships only the simulated one. A name
 * nobody registered falls back on it.
 *
 * The simulated source works its routes out the first time flights are
 * asked for, which takes about a second. That is started here, in the
 * background, so the screen does not freeze when the layer is first
 * switched on. It counts people with a census of its own: a census
 * remembers what it has looked up and is not for sharing between two
 * things running at once.
 *
 * @param airports - The airports; nil gives no traffic
 * @param countries, lights - Where the world's people live: how much
 *                            traffic an airport draws
 * @returns *aviation.Traffic - The traffic; nil without airports
 * @returns notice - Something to tell the user at start-up; "" for none
 */
func openTraffic(airports *aviation.Set, countries []geo.Feature, lights *sky.Lights) (traffic *aviation.Traffic, notice string) {
	if airports == nil {
		return nil, ""
	}
	people := census.New(countries, lights)
	deps := aviation.Deps{
		Airports: airports,
		Weight: func(a *aviation.Airport) float64 {
			near := []census.Patch{{Lat: a.Lat, Lon: a.Lon, Degrees: catchment}}
			return float64(people.Count(near, everyone).Affected)
		},
	}
	source, err := aviation.OpenSource(os.Getenv(aviation.SourceEnv), deps)
	if err != nil {
		notice = err.Error() + "; using " + aviation.DefaultSource
		source, _ = aviation.OpenSource(aviation.DefaultSource, deps)
	}
	go source.Airborne(time.Now()) // warm up: see above
	return aviation.NewTraffic(airports, source, time.Now()), notice
}

// everyone counts every person in a patch: nobody is harmed.
func everyone(lat, lon float64) (out, dead float64) { return 1, 0 }

/**
 * applyFlight - Does what a FlightEffect asks
 *
 * /flight has already checked the request against the same traffic, so a
 * refusal here means the world moved on in between (a flight landed); it
 * is added to the command's reply, not hidden. Without traffic nothing is
 * done.
 *
 * @param ef - What /flight asked for
 */
func (m *Model) applyFlight(ef effects.FlightEffect) {
	if m.skies == nil {
		return
	}
	now := time.Now()
	var err error
	switch ef.Op {
	case effects.FlightLaunch:
		_, err = m.skies.Launch(now, ef.From, ef.To)
	case effects.FlightDivert:
		_, err = m.skies.Divert(now, ef.ID, ef.To)
	case effects.FlightEmergency:
		_, err = m.skies.Emergency(now, ef.ID)
	case effects.FlightPace:
		if p, ok := aviation.PaceNamed(ef.Pace); ok {
			m.skies.SetPace(now, p)
		}
	case effects.FlightClear:
		m.skies.Clear(now)
	case effects.FlightLedgerReset:
		m.skies.ResetLedger(now)
	}
	if err != nil {
		m.aside = "   (not done: " + err.Error() + ")"
	}
}

// flightsShowing reports whether the flights layer is on.
func (m Model) flightsShowing() bool {
	return m.skies != nil && m.layers.IsOn(aviation.FlightsID)
}

/**
 * flightsInWords - The air traffic, for /look
 *
 * @param now - Wall-clock time
 * @returns []string - A line for the sky as a whole, the ledger in a
 *                     line, then a line for each tracked flight; nil
 *                     without traffic, or when the layer is off and
 *                     nothing is tracked
 */
func (m Model) flightsInWords(now time.Time) []string {
	if m.skies == nil {
		return nil
	}
	tracked := m.skies.Tracked(now)
	showing := m.flightsShowing()
	if !showing && len(tracked) == 0 {
		return nil
	}
	pace := m.skies.Pace()
	var head string
	switch {
	case !showing:
		head = fmt.Sprintf("layer off (/world=flights shows them)   %d tracked", len(tracked))
	case m.layers.Variant(aviation.FlightsID) == aviation.OnlyTracked:
		head = fmt.Sprintf("tracked flights only: %d, %d of them on screen", len(tracked), m.painter.FlightsShown())
	default:
		all := m.skies.Flights(now)
		head = fmt.Sprintf("%s (%s), %d on screen   %d tracked",
			aviation.InWords(len(all)-landed(all)), m.skies.SourceName(), m.painter.FlightsShown(), len(tracked))
	}
	lines := []string{head + "   time runs " + pace.Says}
	at := m.skies.Time(now)
	ledger, uncounted := m.skies.Ledger(now)
	lines = append(lines, airtools.LedgerLine(ledger.Totals(), at, uncounted))
	for _, f := range tracked {
		lines = append(lines, airtools.Describe(f, at, pace))
	}
	return lines
}

// landed counts the flights that are on the ground.
func landed(flights []aviation.Flight) (n int) {
	for _, f := range flights {
		if f.Status == aviation.Landed {
			n++
		}
	}
	return n
}
