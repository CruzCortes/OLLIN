// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Flight Sources
//
// Where flights come from. Everything that shows or counts flights asks
// a Source one question: which flights are in the air at this moment?
//
// OLLIN ships one source, "simulated" (simulated.go): flights made up by
// a rule, with no network and no key. It is the only one OLLIN itself
// will ever use: OLLIN downloads nothing while it runs.
//
// THIS IS THE SEAM FOR A FORK that wants real traffic from a flight
// API. Nothing else in OLLIN needs to change:
//
//   1. Add one file to this package (say, livesource.go) with a type
//      that implements Source. Read the API key in its constructor from
//      the environment (os.Getenv); never write a key, or a placeholder
//      for one, into a file.
//   2. Register it in that file:
//          func init() { RegisterSource("live", newLive) }
//   3. Run OLLIN with  OLLIN_FLIGHT_SOURCE=live.
//
// A source may also implement Arrivals ("what landed between these two
// moments?"), which keeps the movement ledger exact. Without it Traffic
// works landings out by watching flights disappear.
//
// A source that reports the real world should also implement RealTime
// and return true: OLLIN then keeps its flight clock on the wall clock
// instead of running time fast. Diverting a flight or declaring an
// emergency still works with any source: Traffic (traffic.go) takes the
// flight over from where the source last put it and flies it itself.

package aviation

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// SourceEnv is the environment variable that picks the flight source by
// its registered name. Unset or empty means DefaultSource.
const SourceEnv = "OLLIN_FLIGHT_SOURCE"

// DefaultSource is the source OLLIN uses unless told otherwise.
const DefaultSource = "simulated"

// Source is somewhere flights come from.
type Source interface {
	// Name is the registered name, for status lines ("simulated").
	Name() string
	// Airborne lists the flights in the air at an instant. Each call
	// stands on its own: the same instant gives the same flights.
	Airborne(at time.Time) []Flight
}

// Arrivals is implemented by a source that can say what has landed, so
// the movement ledger (ledger.go) can be kept without watching every
// moment. A source without it still feeds the ledger: Traffic then
// counts a flight as landed when the source stops reporting it, which
// only works while somebody is looking.
type Arrivals interface {
	// Landed lists the flights that came down after one instant and no
	// later than another, each as it was when it landed.
	Landed(after, upTo time.Time) []Flight
}

// RealTime is implemented by a source that reports the real world, where
// time cannot be run fast.
type RealTime interface {
	RealTime() bool
}

// Deps is what a source may build itself from.
type Deps struct {
	Airports *Set
	// Weight says how much traffic an airport draws, on any scale: the
	// people living near it, for one. Nil means every airport of a size
	// counts the same.
	Weight func(a *Airport) float64
}

// Factory makes a source.
type Factory func(d Deps) (Source, error)

// factories are the registered sources, by lower-case name.
var factories = map[string]Factory{}

// RegisterSource makes a source available under a name. Meant to be
// called from an init function; a name registered twice keeps the last.
func RegisterSource(name string, f Factory) {
	factories[strings.ToLower(strings.TrimSpace(name))] = f
}

// SourceNames lists the registered sources.
func SourceNames() []string {
	names := make([]string, 0, len(factories))
	for n := range factories {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

/**
 * OpenSource - Makes the source registered under a name
 * @param name - A registered name; "" means DefaultSource
 * @param d - What the source may build itself from
 * @returns Source - The source; nil when there is an error
 * @returns error - For a name nobody registered, or a source that could
 *                  not start
 */
func OpenSource(name string, d Deps) (Source, error) {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		name = DefaultSource
	}
	f, ok := factories[name]
	if !ok {
		return nil, fmt.Errorf("no flight source is called %q (there are: %s)", name, strings.Join(SourceNames(), ", "))
	}
	return f(d)
}
