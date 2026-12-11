// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Simulated Flights
//
// The flight source OLLIN ships: made-up traffic over made-up routes
// (network.go), with no network and no key.
//
// It keeps no list of flights. Every route has a rhythm: a flight each
// way every so often, starting from an offset of its own, so the world's
// departures do not all fall on the hour. Asked what is in the air at an
// instant, the source works it out from those rhythms. So the same
// instant always gives the same flights, time can be run fast, slow or
// jumped, and nothing has to be remembered or advanced.
//
// The routes take a moment to work out (every airport against every
// hub), so that is left until flights are first asked for.

package aviation

import (
	"fmt"
	"hash/fnv"
	"math"
	"sync"
	"time"
)

// simulatedAirborne is about how many flights the simulated world has in
// the air at once. The real figure is some ten times this; on a globe of
// a few thousand character cells, this is already a busy sky.
const simulatedAirborne = 1200.0

func init() { RegisterSource(DefaultSource, newSimulated) }

// simulated is the source: the airports, and the routes once worked out.
type simulated struct {
	deps Deps
	once sync.Once
	net  *Network
}

// newSimulated is the factory the source is registered with.
func newSimulated(d Deps) (Source, error) { return &simulated{deps: d}, nil }

// NewSimulated makes the simulated source over routes already worked
// out, for tests and for anyone who wants to choose the routes.
func NewSimulated(n *Network) Source {
	s := &simulated{deps: Deps{Airports: n.Airports}, net: n}
	s.once.Do(func() {})
	return s
}

// Name is the name the source is registered under.
func (s *simulated) Name() string { return DefaultSource }

// network is the routes, worked out the first time they are asked for.
func (s *simulated) network() *Network {
	s.once.Do(func() {
		s.net = BuildNetwork(s.deps.Airports, s.deps.Weight, simulatedAirborne)
	})
	return s.net
}

/**
 * Airborne - Works out the flights in the air at an instant
 *
 * On each route, each way, those are the departures of the last `long`
 * seconds: a flight that lands at this very instant is no longer one.
 *
 * @param at - The flight time
 * @returns []Flight - Every flight flying then, route by route
 */
func (s *simulated) Airborne(at time.Time) []Flight {
	now := float64(at.UnixNano()) / 1e9
	out := make([]Flight, 0, int(simulatedAirborne*1.2))
	// Those that left in the last `long` seconds are still flying.
	s.each(func(sch schedule) {
		first := int64(math.Floor((now-sch.long-sch.offset)/sch.every)) + 1
		last := int64(math.Floor((now - sch.offset) / sch.every))
		for k := first; k <= last; k++ {
			l := sch.leg(k)
			out = append(out, l.flight(at))
		}
	})
	return out
}

/**
 * Landed - Works out the flights that came down between two instants
 *
 * This is Arrivals: the source needs no memory to say what has landed,
 * any more than what is flying.
 *
 * @param after - Flights that came down at or before this are left out
 * @param upTo - Flights that came down later than this are left out
 * @returns []Flight - Each flight as it was when it landed, route by
 *                     route; nil when upTo is not after `after`
 */
func (s *simulated) Landed(after, upTo time.Time) []Flight {
	if !upTo.After(after) {
		return nil
	}
	from, to := float64(after.UnixNano())/1e9, float64(upTo.UnixNano())/1e9
	var out []Flight
	// A flight lands at offset + k*every + long.
	s.each(func(sch schedule) {
		first := int64(math.Floor((from-sch.long-sch.offset)/sch.every)) + 1
		last := int64(math.Floor((to - sch.long - sch.offset) / sch.every))
		for k := first; k <= last; k++ {
			l := sch.leg(k)
			out = append(out, l.flight(l.departed.Add(l.duration)))
		}
	})
	return out
}

// schedule is one route flown one way: a departure every `every`
// seconds, the first of them `offset` seconds after the start of time,
// each `long` seconds in the air.
type schedule struct {
	directed            int // the route and direction, numbered
	from, to            *Airport
	km                  float64
	every, offset, long float64
	seed                uint64
}

// each visits every route, each way.
func (s *simulated) each(visit func(schedule)) {
	n := s.network()
	all := n.Airports.All()
	for ri := range n.Routes {
		r := &n.Routes[ri]
		if r.PerDay <= 0 {
			continue
		}
		sch := schedule{km: r.Km, every: 86400 / r.PerDay, long: FlightTime(r.Km).Seconds()}
		for dir := 0; dir < 2; dir++ {
			sch.directed = 2*ri + dir
			sch.from, sch.to = &all[r.A], &all[r.B]
			if dir == 1 {
				sch.from, sch.to = sch.to, sch.from
			}
			sch.seed = mix(sch.from.IATA, sch.to.IATA)
			sch.offset = sch.every * unitFloat(sch.seed)
			visit(sch)
		}
	}
}

// leg is the schedule's k-th departure.
func (sch schedule) leg(k int64) leg {
	left := sch.offset + float64(k)*sch.every
	l := leg{
		id:   callsign(sch.directed, k),
		from: sch.from.IATA, to: sch.to.IATA,
		a: sch.from.at, b: sch.to.at,
		departed: time.Unix(0, int64(left*1e9)),
		duration: time.Duration(sch.long * 1e9),
	}
	l.seats, l.aboard = load(sch.km, sch.seed, k)
	return l
}

// mix hashes a pair of codes into a number that stays the same from run
// to run.
func mix(a, b string) uint64 {
	h := fnv.New64a()
	h.Write([]byte(a))
	h.Write([]byte{0})
	h.Write([]byte(b))
	return h.Sum64()
}

// scramble spreads a number's bits (splitmix64).
func scramble(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}

// unitFloat turns a hash into a number from 0 up to 1.
func unitFloat(h uint64) float64 { return float64(scramble(h)>>11) / float64(1<<53) }

/**
 * callsign - Names a flight: three letters and four digits ("QKD2417")
 *
 * No two flights in the air share a name: every route and direction has
 * a block of 200 names of its own, and one of them goes to each
 * departure in turn (never 200 of one route in the air at once). The
 * letters and digits are shuffled, one-to-one, so neighbouring routes do
 * not get neighbouring names. A name comes round again 200 departures
 * later, and there are names for 878,800 routes-and-directions (50
 * blocks under each of the 17,576 letterings).
 *
 * @param directed - The route and direction, numbered from 0
 * @param k - Which departure of that route it is; may be negative
 * @returns string - The name
 */
func callsign(directed int, k int64) string {
	const perBlock, blocksPerLetters = 200, 50 // 50 blocks of 200 = the 10,000 numbers
	const letterings = 26 * 26 * 26
	step := int(((k % perBlock) + perBlock) % perBlock)
	number := (directed%blocksPerLetters)*perBlock + step
	number = (number*3331 + 4079) % 10000 // 3331 shares no factor with 10,000
	l := (directed / blocksPerLetters) % letterings
	l = (l*7919 + 1234) % letterings // 7919 shares no factor with 26^3
	return string([]byte{'A' + byte(l/676), 'A' + byte(l/26%26), 'A' + byte(l%26)}) +
		fmt.Sprintf("%04d", number)
}

/**
 * load - How many seats a flight has and how many are taken
 *
 * Bigger aircraft fly the longer routes: 150 seats under 1,500 km, 190
 * under farKm, 300 beyond. Between 70 and 95 in a hundred are filled,
 * the same for the same route and departure every time.
 *
 * @param km - How long the route is
 * @param seed - The route's own number (mix)
 * @param k - Which departure it is
 * @returns seats - How many it can carry
 * @returns aboard - How many it carries
 */
func load(km float64, seed uint64, k int64) (seats, aboard int) {
	switch {
	case km < 1500:
		seats = 150
	case km < farKm:
		seats = 190
	default:
		seats = 300
	}
	full := 0.7 + 0.25*unitFloat(seed^uint64(k)*0x9E3779B97F4A7C15)
	return seats, int(float64(seats)*full + 0.5)
}
