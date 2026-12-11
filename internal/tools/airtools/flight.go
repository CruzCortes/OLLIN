// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Flight Tool
//
// /flight — the air traffic, by hand.
//
//   /flight                      the tracked flights, in a panel
//                                (/flight=list is the same)
//   /flight=jfk,lhr              launch a flight from JFK to Heathrow
//   /flight=divert,OL101,kef     send a flight to another airport
//   /flight=emergency,OL101      send it to the nearest airport
//   /flight=clear                forget every tracked flight
//   /flight=ledger               who went where: the movement ledger
//                                (ledger.go); =ledger,jfk for one
//                                airport, =ledger,reset to start again
//   /flight -speed=sf90          how fast flight time runs
//                                (normal, fast, sf90); also with a launch
//
// A flight launched or changed here is "tracked": drawn in white (amber
// when diverted, red in an emergency) with its name, and listed by
// /look. The rest of the sky is the flight source's traffic, switched
// on and off like any layer (/world=flights).
//
// The tool checks the request and says what will happen; it changes
// nothing itself. The change is asked of the app as a FlightEffect, and
// the layer is switched on with it so the flight can be seen.
//
// airtools is the domain folder for tools about what flies.

package airtools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
)

// Airports is the read-only view of the airports /flight needs.
type Airports interface {
	Find(code string) (*aviation.Airport, bool)
	Nearest(lat, lon float64, biggest aviation.Size) (*aviation.Airport, float64)
}

// Skies is the read-only view of the air traffic /flight needs.
type Skies interface {
	Peek() string
	Find(now time.Time, id string) (aviation.Flight, bool)
	Tracked(now time.Time) []aviation.Flight
	Time(now time.Time) time.Time
	Ledger(now time.Time) (*aviation.Ledger, time.Duration)
	Pace() aviation.Pace
	CanPace() bool
	SourceName() string
}

// Layers is the read-only view of the layer set /flight needs.
type Layers interface {
	IsOn(id string) bool
	Variant(id string) string
}

// The words that, in place of an airport, are something to do.
const (
	doDivert    = "divert"
	doEmergency = "emergency"
	doClear     = "clear"
	doLedger    = "ledger"
	doList      = "list"
)

// flagSpeed sets how fast flight time runs.
const flagSpeed = "speed"

// Flight is the /flight tool.
type Flight struct {
	airports Airports
	skies    Skies
	layers   Layers
	now      func() time.Time
}

/**
 * NewFlight - Creates the /flight tool
 *
 * It only reads what it is given: every change is asked of the app.
 *
 * @param a - The airports
 * @param s - The air traffic
 * @param l - The layer set, to see whether flights are showing
 * @returns *Flight - The tool, reading the wall clock
 */
func NewFlight(a Airports, s Skies, l Layers) *Flight {
	return &Flight{airports: a, skies: s, layers: l, now: time.Now}
}

// Name, Description, Usage and Examples describe the tool (core.Tool).
func (f *Flight) Name() string { return "flight" }

func (f *Flight) Description() string {
	return "Launch a flight between two airports, divert one, declare an emergency on one, " +
		"or set how fast flight time runs. With nothing, list what is tracked."
}

func (f *Flight) Usage() string {
	return "/flight[=<from>,<to> | =divert,<flight>,<airport> | =emergency,<flight> | =ledger[,<airport>|,reset] | =clear] [-speed=normal|fast|sf90]"
}

func (f *Flight) Examples() []string {
	return []string{
		"/flight=jfk,lhr",
		"/flight=divert,OL101,kef",
		"/flight=emergency,OL101",
		"/flight -speed=sf90",
		"/flight=ledger",
		"/flight=ledger,atl",
		"/flight",
		"/flight=clear",
	}
}

// Advice is for an AI agent driving OLLIN.
func (f *Flight) Advice() []string {
	return []string{
		"Airports are named by code (jfk, lhr, or four letters: kjfk). /world=airports shows the codes when zoomed in.",
		"A launch replies with the flight's name (OL101): use it to divert the flight or declare an emergency.",
		"Flights take real seconds to get anywhere: the reply says how many. /look gives each tracked flight's position and progress.",
		"/tp to the origin before launching so the flight is on screen, and /say what you are doing.",
		"/flight=ledger says who has gone where since OLLIN started (flights landed, people moved, busiest airports and routes, flows between countries); =ledger,<airport> for one airport. Feed its numbers to /chart to show them.",
		"Everything here is simulated: no real aircraft is shown or affected.",
	}
}

/**
 * Execute - Checks a request about the air traffic and asks for the change
 *
 * -speed is read first and goes with whatever else was asked. The first
 * argument then decides: nothing or list, clear, ledger, divert,
 * emergency, or two airports for a launch.
 *
 * @param args - What to do, or two airports, and any flags
 * @returns core.Result - The outcome line and the effects to apply
 * @returns error - Always nil
 */
func (f *Flight) Execute(_ context.Context, args []string) (core.Result, error) {
	args, flags := core.SplitFlags(args)
	if bad := flags.Unknown(flagSpeed); bad != "" {
		return core.Result{Text: "unknown flag: " + bad + "   usage: " + f.Usage()}, nil
	}
	// "/flight -speed=sf90" reaches a tool as the flag with no value and
	// "sf90" as an argument: the grammar gives the first "=" to the
	// command. Here a lone speed's name after a bare -speed is its value.
	if v, bare := flags[flagSpeed]; bare && v == "" && len(args) == 1 {
		if _, ok := aviation.PaceNamed(args[0]); ok {
			flags[flagSpeed], args = args[0], nil
		}
	}
	now := f.now()

	// The pace, alone or with whatever else was asked.
	var effs []effects.Effect
	pace := f.skies.Pace()
	if flags.Has(flagSpeed) {
		p, ok := aviation.PaceNamed(flags[flagSpeed])
		switch {
		case !ok:
			return core.Result{Text: "unknown speed: " + flags[flagSpeed] + " (there are: normal, fast, sf90)"}, nil
		case !f.skies.CanPace():
			return core.Result{Text: "the " + f.skies.SourceName() + " flight source runs in real time: its speed cannot be changed"}, nil
		}
		pace = p
		effs = append(effs, effects.FlightEffect{Op: effects.FlightPace, Pace: p.Name})
	}

	word := ""
	if len(args) > 0 {
		word = strings.ToLower(strings.TrimSpace(args[0]))
	}
	switch {
	case len(args) == 0 && flags.Has(flagSpeed):
		return core.Result{Text: "flight time now runs " + pace.Says, Effects: effs}, nil
	case len(args) == 0 || word == doList:
		if len(args) > 1 {
			return core.Result{Text: "list takes nothing else   usage: /flight"}, nil
		}
		res := f.list(now)
		if flags.Has(flagSpeed) {
			res.Text = "flight time now runs " + pace.Says + "   " + res.Text
			res.Effects = append(effs, res.Effects...)
		}
		return res, nil
	case word == doClear:
		if len(args) > 1 {
			return core.Result{Text: "clear takes nothing else   usage: /flight=clear"}, nil
		}
		return core.Result{
			Text:    "tracked flights forgotten; the rest of the sky flies on",
			Effects: append(effs, effects.FlightEffect{Op: effects.FlightClear}),
		}, nil
	case word == doLedger:
		return f.ledger(now, args[1:], effs), nil
	case word == doDivert:
		return f.divert(now, args[1:], pace, effs), nil
	case word == doEmergency:
		return f.emergency(now, args[1:], pace, effs), nil
	}
	return f.launch(args, pace, effs), nil
}

// show is the effect that puts the flights on screen: the layer as it
// is when it is already on, tracked flights only when it was off (one
// flight asked for should not arrive with a thousand others).
func (f *Flight) show() effects.Effect {
	variant := aviation.OnlyTracked
	if f.layers.IsOn(aviation.FlightsID) {
		variant = f.layers.Variant(aviation.FlightsID)
	}
	return effects.LayerEffect{ID: aviation.FlightsID, On: true, Variant: variant}
}

/**
 * launch - Asks for a new flight between two airports
 *
 * @param args - The two airports, by code
 * @param pace - How fast flight time runs, to say how long it is to watch
 * @param effs - Effects already owed (a change of speed), sent first
 * @returns core.Result - The flight's name, distance and time, or what
 *                        is wrong with the request
 */
func (f *Flight) launch(args []string, pace aviation.Pace, effs []effects.Effect) core.Result {
	if len(args) != 2 {
		return core.Result{Text: "a flight needs two airports   usage: /flight=<from>,<to>   (e.g. /flight=jfk,lhr)"}
	}
	from, ok := f.airports.Find(args[0])
	if !ok {
		return core.Result{Text: unknownAirport(args[0])}
	}
	to, ok := f.airports.Find(args[1])
	if !ok {
		return core.Result{Text: unknownAirport(args[1])}
	}
	if from.IATA == to.IATA {
		return core.Result{Text: "a flight needs two different airports"}
	}
	km := kmBetween(from, to)
	long := aviation.FlightTime(km)
	return core.Result{
		Text: fmt.Sprintf("%s leaves %s for %s: %s km, %s in the air (%s to watch)",
			f.skies.Peek(), place(from), place(to), grouped(int64(km+0.5)), hoursMinutes(long), watch(long, pace)),
		Effects: append(effs, effects.FlightEffect{Op: effects.FlightLaunch, From: from.IATA, To: to.IATA}, f.show()),
	}
}

/**
 * divert - Asks for a flight to go to another airport
 *
 * @param now - The time
 * @param args - The flight's name and the airport's code
 * @param pace - How fast flight time runs
 * @param effs - Effects already owed, sent first
 * @returns core.Result - The new distance and time to go, or what is
 *                        wrong with the request
 */
func (f *Flight) divert(now time.Time, args []string, pace aviation.Pace, effs []effects.Effect) core.Result {
	if len(args) != 2 {
		return core.Result{Text: "divert needs a flight and an airport   usage: /flight=divert,<flight>,<airport>"}
	}
	fl, problem := f.flying(now, args[0])
	if problem != "" {
		return core.Result{Text: problem}
	}
	to, ok := f.airports.Find(args[1])
	if !ok {
		return core.Result{Text: unknownAirport(args[1])}
	}
	if to.IATA == fl.To {
		return core.Result{Text: fl.ID + " is already going to " + place(to)}
	}
	km := kmFrom(fl, to)
	long := aviation.CruiseTime(km)
	return core.Result{
		Text: fmt.Sprintf("%s turns for %s instead of %s: %s km, %s to go (%s to watch)",
			fl.ID, place(to), fl.To, grouped(int64(km+0.5)), hoursMinutes(long), watch(long, pace)),
		Effects: append(effs, effects.FlightEffect{Op: effects.FlightDivert, ID: fl.ID, To: to.IATA}, f.show()),
	}
}

/**
 * emergency - Asks for a flight to land at the nearest airport
 *
 * The nearest airport named in the reply is of regional size or larger.
 *
 * @param now - The time
 * @param args - The flight's name
 * @param pace - How fast flight time runs
 * @param effs - Effects already owed, sent first
 * @returns core.Result - Where it is going and how long it has to go, or
 *                        what is wrong with the request
 */
func (f *Flight) emergency(now time.Time, args []string, pace aviation.Pace, effs []effects.Effect) core.Result {
	if len(args) != 1 {
		return core.Result{Text: "emergency needs a flight   usage: /flight=emergency,<flight>"}
	}
	fl, problem := f.flying(now, args[0])
	if problem != "" {
		return core.Result{Text: problem}
	}
	to, km := f.airports.Nearest(fl.Lat, fl.Lon, aviation.Regional)
	if to == nil {
		return core.Result{Text: "there is no airport to land at"}
	}
	long := aviation.CruiseTime(km)
	return core.Result{
		Text: fmt.Sprintf("%s declares an emergency with %d aboard: nearest airport %s, %s km, %s to go (%s to watch)",
			fl.ID, fl.Aboard, place(to), grouped(int64(km+0.5)), hoursMinutes(long), watch(long, pace)),
		Effects: append(effs, effects.FlightEffect{Op: effects.FlightEmergency, ID: fl.ID}, f.show()),
	}
}

/**
 * flying - Finds a flight that can still be changed
 *
 * @param now - The time
 * @param id - The flight's name, in any case
 * @returns fl - The flight
 * @returns problem - Why it cannot be changed (no such flight, or it has
 *                    landed); "" when it can
 */
func (f *Flight) flying(now time.Time, id string) (fl aviation.Flight, problem string) {
	fl, ok := f.skies.Find(now, id)
	switch {
	case !ok:
		return fl, "no flight is called " + strings.ToUpper(strings.TrimSpace(id)) + " (/flight lists the tracked ones)"
	case fl.Status == aviation.Landed:
		return fl, fl.ID + " has landed at " + fl.To
	}
	return fl, ""
}

// list opens a panel of the tracked flights.
func (f *Flight) list(now time.Time) core.Result {
	tracked := f.skies.Tracked(now)
	pace := f.skies.Pace()
	lines := []string{
		"Source: " + f.skies.SourceName() + "   time runs " + pace.Says,
		"",
	}
	if len(tracked) == 0 {
		lines = append(lines,
			"No tracked flights.",
			"",
			"/flight=jfk,lhr          launch one",
			"/world=flights           show the whole sky",
		)
	}
	at := f.skies.Time(now)
	for _, fl := range tracked {
		lines = append(lines, Describe(fl, at, pace))
	}
	summary := fmt.Sprintf("%d tracked   time runs %s", len(tracked), pace.Says)
	return core.Result{
		Text:    summary,
		Effects: []effects.Effect{effects.ShowTextEffect{Title: "Flights", Lines: lines}},
	}
}

/**
 * Describe - One flight in a line of words
 *
 * Shared with /look, so a flight reads the same wherever it is listed.
 *
 * @param fl - The flight
 * @param at - The flight time now
 * @param pace - How fast flight time runs, to say how long is left to watch
 * @returns string - "OL101  JFK to LHR   43% of the way at 51.20, -30.10 ..."
 */
func Describe(fl aviation.Flight, at time.Time, pace aviation.Pace) string {
	route := fl.To
	if fl.From != "" {
		route = fl.From + " to " + fl.To
	}
	if fl.Planned != "" {
		route += " (was going to " + fl.Planned + ")"
	}
	if fl.Status == aviation.Landed {
		return fmt.Sprintf("%s  landed at %s %s ago   %s   %d aboard",
			fl.ID, fl.To, hoursMinutes(at.Sub(fl.Arrives)), route, fl.Aboard)
	}
	state := ""
	switch fl.Status {
	case aviation.Diverted:
		state = "DIVERTED  "
	case aviation.Emergency:
		state = "EMERGENCY  "
	}
	left := fl.Arrives.Sub(at)
	return fmt.Sprintf("%s  %s%s   %.0f%% of the way at %.2f, %.2f   lands in %s (%s to watch)   %d aboard",
		fl.ID, state, route, 100*fl.Progress(at), fl.Lat, fl.Lon, hoursMinutes(left), watch(left, pace), fl.Aboard)
}

// unknownAirport is what to say of a code no airport has.
func unknownAirport(code string) string {
	return "unknown airport: " + strings.TrimSpace(code) + " (use its code: jfk, lhr; /world=airports shows them zoomed in)"
}

// place names an airport: its code and the city it serves.
func place(a *aviation.Airport) string {
	if a.City == "" {
		return a.IATA
	}
	return a.IATA + " (" + a.City + ")"
}

// kmBetween is the distance between two airports.
func kmBetween(a, b *aviation.Airport) float64 {
	return aviation.Km(a.Lat, a.Lon, b.Lat, b.Lon)
}

// kmFrom is the distance from where a flight is to an airport.
func kmFrom(fl aviation.Flight, to *aviation.Airport) float64 {
	return aviation.Km(fl.Lat, fl.Lon, to.Lat, to.Lon)
}

// hoursMinutes writes a length of flight time: "6 h 56 min", "42 min".
func hoursMinutes(d time.Duration) string {
	minutes := int(d.Round(time.Minute) / time.Minute)
	if minutes < 0 {
		minutes = 0
	}
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}
	return fmt.Sprintf("%d h %d min", minutes/60, minutes%60)
}

// watch is how long a stretch of flight time takes on screen at a pace.
func watch(d time.Duration, pace aviation.Pace) string {
	seconds := d.Seconds() / pace.Rate
	switch {
	case seconds < 1:
		return "under a second"
	case seconds < 90:
		return fmt.Sprintf("%.0f s", seconds)
	case seconds < 5400:
		return fmt.Sprintf("%.0f min", seconds/60)
	}
	return fmt.Sprintf("%.1f h", seconds/3600)
}

// grouped writes a count with a comma every three digits.
func grouped(n int64) string {
	s := fmt.Sprint(n)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if neg {
		return "-" + s
	}
	return s
}
