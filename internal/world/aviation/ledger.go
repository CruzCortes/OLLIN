// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Movement Ledger
//
// Who went where. Every flight that lands is written down once: where it
// came from, where it came down, how many were aboard, and how many of
// those were carrying something (an illness, when something that spreads
// is being simulated; none otherwise).
//
// This is what anything that travels with people reads. It does not ask
// the sky what is flying; it asks the ledger who has arrived.
//
// The ledger keeps sums, not every flight, so it stays small however
// long the world runs:
//
//   in all          flights landed, people moved, carriers among them
//   by airport      people out and in, flights in
//   by route        people and flights, each way
//   by country      people from one country to another
//   lately          the last few landings, one by one
//
// A flight is counted where it actually landed: a diverted flight adds
// to the airport it was sent to, not the one on its ticket.
//
// One writer (Traffic, as flights land). Not safe for concurrent use.

package aviation

import (
	"sort"
	"time"
)

// recentKept is how many of the latest landings are kept one by one.
const recentKept = 64

// Landing is one flight's arrival.
type Landing struct {
	ID       string
	From, To string // IATA codes; To is where it actually came down
	Planned  string // where it was going, when that was somewhere else
	Aboard   int
	Carriers int       // of those aboard, how many carried something
	At       time.Time // flight time
	Status   Status    // how it flew: Airborne (as planned) or Diverted; see Record
}

// Tally is what the ledger knows about one airport.
type Tally struct {
	Out, In      int64 // people who left from it, people who landed at it
	Flights      int64 // flights that landed at it
	CarriersIn   int64 // of the people in, how many carried something
	DivertedHere int64 // flights that landed here and were not meant to
}

// Flow is people moved from one place to another.
type Flow struct {
	From, To string // airport codes, or country codes
	People   int64
	Flights  int64
	Carriers int64
}

// Ledger is the record of who went where.
type Ledger struct {
	// Carriers, when set, says how many of a landing flight's people
	// carried something. Whatever simulates a thing that spreads sets
	// it; nil means nobody did.
	Carriers func(f Flight) int

	airports *Set
	since    time.Time // flight time the record begins at
	flights  int64
	people   int64
	carriers int64
	diverted int64

	byAirport map[string]*Tally
	byRoute   map[[2]string]*Flow
	byCountry map[[2]string]*Flow
	recent    []Landing // oldest first, at most recentKept
}

// NewLedger starts an empty record at a flight time. The airports give
// each landing its countries.
func NewLedger(airports *Set, since time.Time) *Ledger {
	l := &Ledger{airports: airports}
	l.Reset(since)
	return l
}

// Reset empties the record and starts it again at a flight time. The
// Carriers hook is kept.
func (l *Ledger) Reset(since time.Time) {
	l.since = since
	l.flights, l.people, l.carriers, l.diverted = 0, 0, 0, 0
	l.byAirport = map[string]*Tally{}
	l.byRoute = map[[2]string]*Flow{}
	l.byCountry = map[[2]string]*Flow{}
	l.recent = nil
}

/**
 * Record - Writes a landed flight down
 *
 * A flight handed over as Landed is written as Airborne (it flew as
 * planned) or, when it had been going somewhere else, as Diverted; any
 * other status is kept as it is. The Carriers hook is asked once for
 * each flight written. A flight with nowhere to land is not written.
 *
 * @param f - The flight, as it was when it landed
 * @param at - The flight time it landed
 * @returns Landing - What was written; zero when nothing was
 */
func (l *Ledger) Record(f Flight, at time.Time) Landing {
	if f.To == "" {
		return Landing{} // nowhere to count it
	}
	status := f.Status
	if status == Landed {
		status = Airborne // it flew as planned
		if f.Planned != "" {
			status = Diverted
		}
	}
	in := Landing{
		ID: f.ID, From: f.From, To: f.To, Planned: f.Planned,
		Aboard: max(f.Aboard, 0), At: at, Status: status,
	}
	if l.Carriers != nil {
		in.Carriers = min(max(l.Carriers(f), 0), in.Aboard)
	}
	people, carriers := int64(in.Aboard), int64(in.Carriers)

	l.flights++
	l.people += people
	l.carriers += carriers
	if in.Planned != "" {
		l.diverted++
	}

	to := l.tally(in.To)
	to.In += people
	to.Flights++
	to.CarriersIn += carriers
	if in.Planned != "" {
		to.DivertedHere++
	}
	if in.From != "" {
		l.tally(in.From).Out += people
		add(l.byRoute, in.From, in.To, people, carriers)
		if a, ok := l.airports.Find(in.From); ok {
			if b, ok := l.airports.Find(in.To); ok && a.Country != "" && b.Country != "" && a.Country != b.Country {
				add(l.byCountry, a.Country, b.Country, people, carriers)
			}
		}
	}

	l.recent = append(l.recent, in)
	if len(l.recent) > recentKept {
		l.recent = append(l.recent[:0], l.recent[len(l.recent)-recentKept:]...)
	}
	return in
}

// tally is the running count for one airport, started on first use.
func (l *Ledger) tally(code string) *Tally {
	t := l.byAirport[code]
	if t == nil {
		t = &Tally{}
		l.byAirport[code] = t
	}
	return t
}

// add counts one flight and its people on the flow between two places.
func add(flows map[[2]string]*Flow, from, to string, people, carriers int64) {
	f := flows[[2]string{from, to}]
	if f == nil {
		f = &Flow{From: from, To: to}
		flows[[2]string{from, to}] = f
	}
	f.People += people
	f.Flights++
	f.Carriers += carriers
}

// Totals is the record summed up: four counts and when it began.
type Totals struct {
	Since    time.Time // flight time the record begins at
	Flights  int64     // flights landed
	People   int64     // people moved
	Carriers int64     // of those, how many carried something
	Diverted int64     // flights that landed somewhere they were not going
}

// Totals sums the record up.
func (l *Ledger) Totals() Totals {
	return Totals{l.since, l.flights, l.people, l.carriers, l.diverted}
}

// Airport is what the record holds for one airport, by IATA code; zero
// for one nothing has flown to or from.
func (l *Ledger) Airport(code string) Tally {
	if t := l.byAirport[code]; t != nil {
		return *t
	}
	return Tally{}
}

// Busy is an airport with its tally.
type Busy struct {
	Code string
	Tally
}

// Busiest lists the airports most people have passed through (in and
// out together), most first.
func (l *Ledger) Busiest(n int) []Busy {
	out := make([]Busy, 0, len(l.byAirport))
	for code, t := range l.byAirport {
		out = append(out, Busy{code, *t})
	}
	sort.Slice(out, func(a, b int) bool {
		pa, pb := out[a].In+out[a].Out, out[b].In+out[b].Out
		if pa != pb {
			return pa > pb
		}
		return out[a].Code < out[b].Code
	})
	return out[:min(max(n, 0), len(out))]
}

// Routes lists the routes most people have flown, one way, most first.
func (l *Ledger) Routes(n int) []Flow { return top(l.byRoute, n) }

// Countries lists the flows of people from one country to another, most
// first. Flights inside one country are not in it.
func (l *Ledger) Countries(n int) []Flow { return top(l.byCountry, n) }

// Into lists where the people landing in one airport came from, most
// first.
func (l *Ledger) Into(code string, n int) []Flow {
	only := map[[2]string]*Flow{}
	for key, f := range l.byRoute {
		if key[1] == code {
			only[key] = f
		}
	}
	return top(only, n)
}

// top lists the n flows with most people, most first; ties go by name.
func top(flows map[[2]string]*Flow, n int) []Flow {
	out := make([]Flow, 0, len(flows))
	for _, f := range flows {
		out = append(out, *f)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].People != out[b].People {
			return out[a].People > out[b].People
		}
		if out[a].From != out[b].From {
			return out[a].From < out[b].From
		}
		return out[a].To < out[b].To
	})
	return out[:min(max(n, 0), len(out))]
}

// Recent lists the latest landings, newest first.
func (l *Ledger) Recent(n int) []Landing {
	n = min(max(n, 0), len(l.recent))
	out := make([]Landing, n)
	for i := range out {
		out[i] = l.recent[len(l.recent)-1-i]
	}
	return out
}
