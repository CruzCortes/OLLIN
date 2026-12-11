// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Air Traffic
//
// Everything in the air, and the hand that can change it. Traffic joins
// two kinds of flight into one list:
//
//   THE SOURCE'S    The world's traffic, as the flight source reports it
//                   (source.go): simulated by default.
//
//   ITS OWN         Flights somebody asked for (Launch: "a plane from
//                   JFK to Heathrow"), and flights taken over from the
//                   source to change their course (Divert, Emergency).
//                   These are tracked: drawn brighter, named, and
//                   listed by /look. A flight taken over is flown by
//                   Traffic from where it was at that moment, and the
//                   source's copy of it is hidden; so changing a
//                   flight's course works with any source, a real one
//                   included.
//
// Traffic also keeps the flight clock (clock.go). Every method takes the
// wall-clock time and works in flight time inside.
//
// One writer: the app, applying an effect. Tools only ask (Find, Tracked,
// Ledger, Peek); asking may write the ledger up, but never changes a
// flight. Not safe for concurrent use.

package aviation

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// landedFor is how long, in flight time, a tracked flight stays listed
// after it lands.
const landedFor = 6 * time.Hour

// Traffic is everything in the air.
type Traffic struct {
	airports *Set
	source   Source
	clock    clock
	live     bool // the source reports the real world: time is not run fast

	own    []*leg          // flights Traffic flies itself, oldest first
	hidden map[string]bool // source flights taken over, by ID
	serial int             // how many flights have been launched

	ledger  *Ledger
	settled time.Time // flight time the ledger is written up to
	// uncounted is how much flight time went by unrecorded: stretches
	// too long to catch up on, when nobody looked for a long while.
	uncounted time.Duration
	// taken are source flights taken over, with when each was due to
	// land: the source will still report that landing, which did not
	// happen and is not counted.
	taken map[string]time.Time
	// watched is the source's last list, for a source that cannot say
	// what has landed: a flight gone from it has landed.
	watched map[string]Flight
}

/**
 * NewTraffic - Creates the air traffic over a set of airports
 * @param airports - The airports
 * @param source - Where the world's traffic comes from; nil = none, only
 *                 flights that are launched
 * @param start - The wall-clock time now: flight time starts from it
 * @returns *Traffic - The traffic, at the default pace (PaceFast), or in
 *                     real time over a source that reports the real world
 */
func NewTraffic(airports *Set, source Source, start time.Time) *Traffic {
	t := &Traffic{airports: airports, source: source, hidden: map[string]bool{}, taken: map[string]time.Time{}}
	t.clock = newClock(start, PaceFast)
	t.ledger, t.settled = NewLedger(airports, start), start
	if rt, ok := source.(RealTime); ok && rt.RealTime() {
		t.live, t.clock = true, newClock(start, paceReal)
	}
	return t
}

// SourceName names where the world's traffic comes from ("simulated").
func (t *Traffic) SourceName() string {
	if t.source == nil {
		return "none"
	}
	return t.source.Name()
}

// Pace is how fast flight time is running.
func (t *Traffic) Pace() Pace { return t.clock.pace }

// CanPace reports whether the pace can be changed: not when the source
// reports the real world.
func (t *Traffic) CanPace() bool { return !t.live }

// SetPace changes how fast flight time runs, from now on.
func (t *Traffic) SetPace(now time.Time, p Pace) {
	if t.CanPace() {
		t.clock.setPace(now, p)
	}
}

// Time is the flight time at a wall-clock instant.
func (t *Traffic) Time(now time.Time) time.Time { return t.clock.at(now) }

/**
 * Flights - Everything in the air at a wall-clock instant
 * @param now - The wall-clock time
 * @returns []Flight - The source's flights (but for those taken over),
 *                     then Traffic's own: flying, or lately landed
 */
func (t *Traffic) Flights(now time.Time) []Flight {
	at := t.clock.at(now)
	// A list of Traffic's own: what the source hands over is the
	// source's (it may be keeping it), and is only read.
	var theirs []Flight
	if t.source != nil {
		theirs = t.source.Airborne(at)
	}
	if theirs == nil {
		theirs = []Flight{} // asked and empty, not "not asked"
	}
	t.settle(at, theirs, false)
	t.tidy(at)
	out := make([]Flight, 0, len(theirs)+len(t.own))
	still := map[string]bool{}
	for _, f := range theirs {
		if t.hidden[f.ID] {
			still[f.ID] = true
			continue
		}
		out = append(out, f)
	}
	// A hidden flight the source no longer reports is over: its name is
	// free again.
	for id := range t.hidden {
		if !still[id] && !t.flying(id, at) {
			delete(t.hidden, id)
		}
	}
	for _, l := range t.own {
		out = append(out, l.flight(at))
	}
	return out
}

// Tracked lists only Traffic's own flights: those asked for or changed.
func (t *Traffic) Tracked(now time.Time) []Flight {
	at := t.clock.at(now)
	t.settle(at, nil, false)
	t.tidy(at)
	out := make([]Flight, 0, len(t.own))
	for _, l := range t.own {
		out = append(out, l.flight(at))
	}
	return out
}

// tidy forgets tracked flights that landed long ago.
func (t *Traffic) tidy(at time.Time) {
	kept := t.own[:0]
	for _, l := range t.own {
		if at.Sub(l.departed.Add(l.duration)) < landedFor {
			kept = append(kept, l)
		}
	}
	for i := len(kept); i < len(t.own); i++ {
		t.own[i] = nil
	}
	t.own = kept
}

// flying reports whether one of Traffic's own flights of this name is
// still in the air.
func (t *Traffic) flying(id string, at time.Time) bool {
	for _, l := range t.own {
		if l.id == id && !l.over(at) {
			return true
		}
	}
	return false
}

/**
 * Find - Looks a flight up by name
 * @param now - The wall-clock time
 * @param id - Its name, in any case ("ol1042")
 * @returns Flight - The flight: Traffic's own of that name (the newest)
 *                    before the source's
 * @returns bool - False when nothing of that name is flying or lately
 *                 landed
 */
func (t *Traffic) Find(now time.Time, id string) (Flight, bool) {
	id = strings.ToUpper(strings.TrimSpace(id))
	if id == "" {
		return Flight{}, false
	}
	at := t.clock.at(now)
	for i := len(t.own) - 1; i >= 0; i-- { // the newest of a name first
		if t.own[i].id == id {
			return t.own[i].flight(at), true
		}
	}
	if t.source != nil && !t.hidden[id] {
		for _, f := range t.source.Airborne(at) {
			if f.ID == id {
				return f, true
			}
		}
	}
	return Flight{}, false
}

// Peek is the name the next launched flight will be given. It changes
// nothing: a tool can say the name before the app launches the flight.
func (t *Traffic) Peek() string { return fmt.Sprintf("OL%d", 101+t.serial) }

/**
 * Launch - Sends a flight from one airport to another, leaving now
 * @param now - The wall-clock time
 * @param from, to - Airport codes (IATA or ICAO)
 * @returns Flight - The flight as it leaves, tracked and named by Peek
 * @returns error - For an unknown airport or a flight to where it is
 */
func (t *Traffic) Launch(now time.Time, from, to string) (Flight, error) {
	a, ok := t.airports.Find(from)
	if !ok {
		return Flight{}, fmt.Errorf("unknown airport: %s", from)
	}
	b, ok := t.airports.Find(to)
	if !ok {
		return Flight{}, fmt.Errorf("unknown airport: %s", to)
	}
	if a.IATA == b.IATA {
		return Flight{}, errors.New("a flight needs two different airports")
	}
	at := t.clock.at(now)
	km := kmBetween(a.at, b.at)
	l := &leg{
		id:   t.Peek(),
		from: a.IATA, to: b.IATA,
		a: a.at, b: b.at,
		departed: at, duration: FlightTime(km),
		tracked: true,
	}
	l.seats, l.aboard = load(km, mix(a.IATA, b.IATA), int64(t.serial))
	t.serial++
	t.own = append(t.own, l)
	return l.flight(at), nil
}

/**
 * Divert - Sends a flight in the air to another airport
 * @param now - The wall-clock time
 * @param id - The flight's name
 * @param to - The airport to go to instead (IATA or ICAO)
 * @returns Flight - The flight on its new course
 * @returns error - When it is not flying or the airport is unknown
 */
func (t *Traffic) Divert(now time.Time, id, to string) (Flight, error) {
	b, ok := t.airports.Find(to)
	if !ok {
		return Flight{}, fmt.Errorf("unknown airport: %s", to)
	}
	return t.reroute(now, id, b, Diverted)
}

/**
 * Emergency - Sends a flight in the air to the nearest airport
 *
 * The nearest that an airliner can use: a hub or a regional airport.
 *
 * @param now - The wall-clock time
 * @param id - The flight's name
 * @returns Flight - The flight on its way down
 * @returns error - When it is not flying or there is no airport to use
 */
func (t *Traffic) Emergency(now time.Time, id string) (Flight, error) {
	f, ok := t.Find(now, id)
	if !ok {
		return Flight{}, fmt.Errorf("no flight is called %s", strings.ToUpper(strings.TrimSpace(id)))
	}
	b, _ := t.airports.Nearest(f.Lat, f.Lon, Regional)
	if b == nil {
		return Flight{}, errors.New("there is no airport to land at")
	}
	return t.reroute(now, id, b, Emergency)
}

/**
 * reroute - Points a flight at a new airport from where it is now
 *
 * A flight of the source's is taken over: Traffic flies it from here and
 * the source's copy is hidden. The new leg has no ground margin (it is
 * already in the air) and keeps the airport it first left from. Sent back
 * to where it was planned to go, a diverted flight is on its plan again.
 *
 * @param now - The wall-clock time
 * @param id - The flight's name, in any case
 * @param to - The airport to fly to
 * @param status - Diverted or Emergency
 * @returns Flight - The flight on its new course, tracked
 * @returns error - When no flight has the name or it has landed
 */
func (t *Traffic) reroute(now time.Time, id string, to *Airport, status Status) (Flight, error) {
	id = strings.ToUpper(strings.TrimSpace(id))
	f, ok := t.Find(now, id)
	if !ok {
		return Flight{}, fmt.Errorf("no flight is called %s", id)
	}
	if f.Status == Landed {
		return Flight{}, fmt.Errorf("%s has landed at %s", id, f.To)
	}
	at := t.clock.at(now)
	here := vecOf(f.Lat, f.Lon)
	planned := f.Planned
	if planned == "" {
		planned = f.To
	}
	if planned == to.IATA {
		planned = "" // sent back to where it was going all along
		if status == Diverted {
			status = Airborne
		}
	}
	next := &leg{
		id: id, from: f.From, to: to.IATA, planned: planned,
		a: here, b: to.at,
		// The times are of this leg: it "departs" from where it is now.
		departed: at,
		duration: CruiseTime(kmBetween(here, to.at)),
		seats:    f.Seats, aboard: f.Aboard,
		status: status, tracked: true,
	}

	// Its old self goes: Traffic's own leg is replaced, the source's is
	// hidden.
	replaced := false
	for i, l := range t.own {
		if l.id == id && !l.over(at) {
			t.own[i], replaced = next, true
		}
	}
	if !replaced {
		due := f.Arrives
		if due.IsZero() {
			due = at.Add(dueUnknown) // a source that does not say when
		}
		t.hidden[id], t.taken[id] = true, due
		t.own = append(t.own, next)
	}
	return next.flight(at), nil
}

// dueUnknown is how long a taken-over flight is remembered when its
// source does not say when it was due to land.
const dueUnknown = 24 * time.Hour

// Clear forgets every tracked flight and gives the source's flights
// back their own courses. One that was taken over and has already come
// down stays down: the ledger has it where it landed, and the source's
// copy of it stays out of the sky and out of the count.
func (t *Traffic) Clear(now time.Time) {
	at := t.clock.at(now)
	t.settle(at, nil, true) // whatever has landed is written down first
	hidden := map[string]bool{}
	for _, l := range t.own {
		if _, was := t.taken[l.id]; !was {
			continue
		}
		if l.over(at) {
			hidden[l.id] = true
		} else {
			delete(t.taken, l.id)
		}
	}
	t.own, t.hidden = nil, hidden
}

// forget drops taken-over flights that were due down before an instant
// the ledger will never be written up for again: their names go round
// (simulated.go, callsign) and must not swallow a later flight's landing.
func (t *Traffic) forget(before time.Time) {
	for id, due := range t.taken {
		if !due.After(before) {
			delete(t.taken, id)
		}
	}
}

// settleEvery is how much flight time may pass between two writings-up
// of the ledger from the source: often enough to read as live, seldom
// enough not to ask the source what landed for every frame.
const settleEvery = 5 * time.Minute

// catchUpMost is the longest stretch of flight time the ledger is
// written up for in one go. With time running an hour a second, a
// morning left alone is months of flights; past this the stretch is
// left out and said to be.
const catchUpMost = 30 * 24 * time.Hour

// catchUpStep is how much flight time is asked of the source at once
// while catching up.
const catchUpStep = 6 * time.Hour

/**
 * Ledger - The record of who went where, written up to now
 * @param now - The wall-clock time
 * @returns *Ledger - The record; read it, do not write to it
 * @returns uncounted - Flight time that went by unrecorded, because
 *                      nobody looked for too long
 */
func (t *Traffic) Ledger(now time.Time) (ledger *Ledger, uncounted time.Duration) {
	t.settle(t.clock.at(now), nil, true) // up to this very moment
	return t.ledger, t.uncounted
}

// ResetLedger empties the record and starts it again from now.
func (t *Traffic) ResetLedger(now time.Time) {
	at := t.clock.at(now)
	t.ledger.Reset(at)
	t.settled, t.uncounted = at, 0
	t.forget(at)
	for _, l := range t.own {
		l.logged = l.over(at)
	}
}

/**
 * settle - Writes into the ledger every flight landed since last time
 *
 * Traffic's own are written as they land, the source's every settleEvery
 * of flight time. A source that can say what landed (Arrivals) is asked
 * for the stretch since the last writing-up, catchUpStep at a time and
 * no more than catchUpMost in all; any other is taken to have landed
 * whatever it listed last time and lists no more. A flight taken over is
 * not counted a second time when the source reports it down.
 *
 * @param at - The flight time to write up to
 * @param theirs - The source's list for this instant when the caller has
 *                 it; nil when not
 * @param now - Write the source's up at once, however lately it was done
 */
func (t *Traffic) settle(at time.Time, theirs []Flight, now bool) {
	for _, l := range t.own {
		if !l.logged && l.over(at) {
			l.logged = true
			t.ledger.Record(l.flight(at), l.departed.Add(l.duration))
		}
	}
	if t.source == nil || !at.After(t.settled) || (!now && at.Sub(t.settled) < settleEvery) {
		return
	}
	from := t.settled
	if gap := at.Sub(from); gap > catchUpMost {
		t.uncounted += gap - catchUpMost
		from = at.Add(-catchUpMost)
	}
	t.settled = at
	defer t.forget(from) // by the end, nothing due before `from` is still owed

	if src, ok := t.source.(Arrivals); ok {
		// A stretch at a time, in the order they came down: a long
		// catch-up is never one enormous list.
		for from.Before(at) {
			upTo := from.Add(catchUpStep)
			if upTo.After(at) {
				upTo = at
			}
			landed := src.Landed(from, upTo)
			sort.SliceStable(landed, func(a, b int) bool { return landed[a].Arrives.Before(landed[b].Arrives) })
			for _, f := range landed {
				if due, was := t.taken[f.ID]; was && f.Arrives.Sub(due).Abs() < time.Minute {
					continue // it came down somewhere else, as one of Traffic's own
				}
				t.ledger.Record(f, f.Arrives)
			}
			from = upTo
		}
		return
	}

	// A source that cannot say what landed: whatever it listed last time
	// and lists no more has come down where it was going.
	if theirs == nil {
		theirs = t.source.Airborne(at)
	}
	// An empty list where there were flights is taken for a hiccup, not
	// for everything landing at once.
	if len(theirs) == 0 && len(t.watched) > 0 {
		return
	}
	flyingNow := make(map[string]Flight, len(theirs))
	for _, f := range theirs {
		flyingNow[f.ID] = f
	}
	for id, f := range t.watched {
		if _, flying := flyingNow[id]; flying {
			continue
		}
		if _, was := t.taken[id]; was {
			delete(t.taken, id)
			continue
		}
		f.Status = Landed
		t.ledger.Record(f, at)
	}
	t.watched = flyingNow
}
