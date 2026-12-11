// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Flight Tool: The Movement Ledger
//
// /flight=ledger — who went where.
//
//   /flight=ledger          the whole record, in a panel
//   /flight=ledger,jfk      one airport: people in and out, and where
//                           those who landed came from
//   /flight=ledger,reset    empty the record and start it again
//
// The record itself is aviation's (internal/world/aviation/ledger.go);
// this file only puts it into words.

package airtools

import (
	"fmt"
	"strings"
	"time"

	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
)

// doReset, after "ledger", empties the record.
const doReset = "reset"

// How many rows each list of the panel shows.
const (
	busiestShown = 10
	routesShown  = 8
	flowsShown   = 8
	latestShown  = 8
)

/**
 * ledger - The movement ledger in a panel, one airport's part, or a reset
 *
 * @param now - The time
 * @param args - Nothing, an airport's code, or "reset"
 * @param effs - Effects already owed, sent first
 * @returns core.Result - The ledger in one line with the panel to open,
 *                        the reset, or what is wrong with the request
 */
func (f *Flight) ledger(now time.Time, args []string, effs []effects.Effect) core.Result {
	if len(args) > 1 {
		return core.Result{Text: "ledger takes one airport, or reset   usage: /flight=ledger[,<airport>|,reset]"}
	}
	if len(args) == 1 && strings.EqualFold(strings.TrimSpace(args[0]), doReset) {
		return core.Result{
			Text:    "the ledger is empty; it starts again from now",
			Effects: append(effs, effects.FlightEffect{Op: effects.FlightLedgerReset}),
		}
	}
	ledger, uncounted := f.skies.Ledger(now)
	at := f.skies.Time(now)
	if len(args) == 1 {
		a, ok := f.airports.Find(args[0])
		if !ok {
			return core.Result{Text: unknownAirport(args[0])}
		}
		return f.ledgerOf(a, ledger, at, effs)
	}

	t := ledger.Totals()
	lines := []string{
		"Who went where since " + since(t, at) + ".",
		"Source: " + f.skies.SourceName() + ".",
		"",
		"Landed      " + flightsOf(t.Flights),
		fmt.Sprintf("Moved       %s people", grouped(t.People)),
		fmt.Sprintf("Diverted    %s landed somewhere they were not going", grouped(t.Diverted)),
		"Carriers    " + carriers(t.Carriers, ledger.Carriers != nil),
	}
	if uncounted > 0 {
		lines = append(lines, "",
			"Not counted: "+span(uncounted)+" of flight time that went by",
			"while nobody was looking (too long to catch up on).")
	}

	if busiest := ledger.Busiest(busiestShown); len(busiest) > 0 {
		lines = append(lines, "", "BUSIEST AIRPORTS              people in   people out  flights in")
		for _, b := range busiest {
			lines = append(lines, fmt.Sprintf("  %-26s %10s %12s %11s",
				clip(f.name(b.Code), 26), grouped(b.In), grouped(b.Out), grouped(b.Flights)))
		}
	}
	if routes := ledger.Routes(routesShown); len(routes) > 0 {
		lines = append(lines, "", "BUSIEST ROUTES (one way)         people     flights")
		for _, r := range routes {
			lines = append(lines, fmt.Sprintf("  %s to %s %26s %11s", r.From, r.To, grouped(r.People), grouped(r.Flights)))
		}
	}
	if flows := ledger.Countries(flowsShown); len(flows) > 0 {
		lines = append(lines, "", "BETWEEN COUNTRIES (one way)      people     flights")
		for _, c := range flows {
			lines = append(lines, fmt.Sprintf("  %-2s to %-2s %28s %11s", c.From, c.To, grouped(c.People), grouped(c.Flights)))
		}
	}
	if latest := ledger.Recent(latestShown); len(latest) > 0 {
		lines = append(lines, "", "LATEST LANDINGS")
		for _, in := range latest {
			lines = append(lines, "  "+landing(in, at))
		}
	}
	lines = append(lines, "", "/flight=ledger,<airport>   one airport      /flight=ledger,reset   start again")

	return core.Result{
		Text:    LedgerLine(t, at, uncounted),
		Effects: append(effs, effects.ShowTextEffect{Title: "Movement Ledger", Lines: lines}),
	}
}

/**
 * ledgerOf - The record for one airport
 *
 * @param a - The airport
 * @param ledger - The whole record
 * @param at - The flight time now
 * @param effs - Effects already owed, sent first
 * @returns core.Result - People in and out in one line, with a panel
 *                        that adds where those who landed came from
 */
func (f *Flight) ledgerOf(a *aviation.Airport, ledger *aviation.Ledger, at time.Time, effs []effects.Effect) core.Result {
	t := ledger.Airport(a.IATA)
	lines := []string{
		a.Name,
		place(a) + "   since " + since(ledger.Totals(), at) + ".",
		"",
		fmt.Sprintf("People in     %s on %s", grouped(t.In), flightsOf(t.Flights)),
		fmt.Sprintf("People out    %s", grouped(t.Out)),
		"Carriers in   " + carriers(t.CarriersIn, ledger.Carriers != nil),
	}
	if t.DivertedHere > 0 {
		lines = append(lines, "Diverted here "+flightsOf(t.DivertedHere)+" going somewhere else")
	}
	if from := ledger.Into(a.IATA, routesShown); len(from) > 0 {
		lines = append(lines, "", "WHERE THOSE WHO LANDED CAME FROM     people     flights")
		for _, r := range from {
			lines = append(lines, fmt.Sprintf("  %-28s %12s %11s", clip(f.name(r.From), 28), grouped(r.People), grouped(r.Flights)))
		}
	}
	summary := fmt.Sprintf("%s: %s people in on %s, %s people out", a.IATA, grouped(t.In), flightsOf(t.Flights), grouped(t.Out))
	return core.Result{
		Text:    summary,
		Effects: append(effs, effects.ShowTextEffect{Title: "Movement Ledger: " + a.IATA, Lines: lines}),
	}
}

/**
 * LedgerLine - The whole ledger in one line
 *
 * Shared with /look.
 *
 * @param t - The ledger's totals
 * @param at - The flight time now
 * @param uncounted - Flight time that went by unrecorded
 * @returns string - "ledger: 1,204 flights landed, 212,400 people moved
 *                   in 2 d 4 h of flight time ..."
 */
func LedgerLine(t aviation.Totals, at time.Time, uncounted time.Duration) string {
	line := fmt.Sprintf("ledger: %s landed, %s people moved in %s of flight time",
		flightsOf(t.Flights), grouped(t.People), span(at.Sub(t.Since)-uncounted))
	if uncounted > 0 {
		line += " (" + span(uncounted) + " more went by uncounted)"
	}
	return line + " (/flight=ledger for who went where)"
}

// since says when the record began and how long ago that is.
func since(t aviation.Totals, at time.Time) string {
	return t.Since.UTC().Format("2 Jan 15:04") + " UTC flight time (" + span(at.Sub(t.Since)) + " ago)"
}

// carriers says how many carried something, or why that is nothing.
func carriers(n int64, simulated bool) string {
	if !simulated {
		return "none: nothing that spreads is being simulated"
	}
	return grouped(n) + " of them carried it"
}

// landing is one arrival in a line.
func landing(in aviation.Landing, at time.Time) string {
	route := in.To
	if in.From != "" {
		route = in.From + " to " + in.To
	}
	if in.Planned != "" {
		route += " (was going to " + in.Planned + ")"
	}
	return fmt.Sprintf("%-8s %s   %d aboard   %s ago", in.ID, route, in.Aboard, span(at.Sub(in.At)))
}

// name is an airport's code with the city it serves.
func (f *Flight) name(code string) string {
	if a, ok := f.airports.Find(code); ok {
		return place(a)
	}
	return code
}

// flightsOf counts flights in words: "1 flight", "1,204 flights".
func flightsOf(n int64) string {
	if n == 1 {
		return "1 flight"
	}
	return grouped(n) + " flights"
}

// span writes a stretch of flight time: "42 min", "6 h 56 min", and from
// a day up in days and hours, "2 d 4 h".
func span(d time.Duration) string {
	if d < 24*time.Hour {
		return hoursMinutes(d)
	}
	hours := int(d.Round(time.Hour) / time.Hour)
	return fmt.Sprintf("%d d %d h", hours/24, hours%24)
}

// clip shortens text to n characters, the last of them an ellipsis.
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
