// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Air Routes
//
// Which airports have flights between them, and how many a day. Made up
// by a rule, not downloaded:
//
//   Two airports that both draw a lot of traffic, and are not too far
//   apart, get a lot of flights between them.
//
// (The "gravity model" of transport planning: pull = weight x weight /
// distance, here with 300 km added to the distance.) Every airport is
// joined to the hubs that pull on it most: a local airport to one, a
// regional one to three, a hub to nine other hubs, and to its three
// strongest far-away hubs besides, so there are ocean crossings and not
// only short hops. A main gateway is joined to more.
//
// What an airport's weight is made of, most telling first: whether it is
// one of the world's main gateways (gateways.go), its size, whether it
// shares its city with other airports, and, a little, how many people
// live around it.
//
// The result is believable, not real: Atlanta to Orlando will be busy
// and Anchorage to Lagos will not exist, but no timetable was consulted.

package aviation

import (
	"math"
	"sort"
)

// Route is a pair of airports with flights between them.
type Route struct {
	A, B   int     // positions in the set's list, A < B
	Km     float64 // distance
	PerDay float64 // flights a day, each way
}

// Network is every route.
type Network struct {
	Airports *Set
	Routes   []Route
}

const (
	// minRouteKm is the shortest hop worth a flight.
	minRouteKm = 150.0
	// farKm is where a route counts as long-haul.
	farKm = 4000.0
	// maxPerDay caps the busiest routes, each way.
	maxPerDay = 48.0
	// emptyPlace is added to every airport's weight, so that one nobody
	// lives beside still counts for something.
	emptyPlace = 100000.0
	// peopleCount is how much the people living near an airport count
	// toward its traffic: the power their number is raised to. Low,
	// because who flies depends far more on what kind of airport it is
	// than on how crowded the land around it is.
	peopleCount = 0.15
)

// sameCity is how close two airports are (the cosine of 80 km seen from
// the Earth's centre) to count as serving one place.
var sameCity = math.Cos(80 / earthKm)

// How many hubs each size of airport is joined to: its strongest pulls
// at any distance, and its strongest among the far-away ones.
var (
	linksNear = [sizes]int{Hub: 9, Regional: 3, Local: 1}
	linksFar  = [sizes]int{Hub: 3, Regional: 0, Local: 0}
)

// A main gateway (gateways.go) is joined to more: it is where the
// world changes planes.
const gatewayNear, gatewayFar = 16, 8

// sizeShare is how much of the traffic around it an airport of a size
// takes: a hub most of it, a local field a little.
var sizeShare = [sizes]float64{Hub: 1, Regional: 0.3, Local: 0.08}

// pull is how strongly a hub draws flights from an airport.
type pull struct {
	hub  int
	km   float64
	pull float64
}

/**
 * strongest - Adds a pull to a short list of the strongest seen
 *
 * The list is strongest first and never longer than the room it was made
 * with. Ties keep the one seen first, so the result does not depend on
 * chance.
 *
 * @param list - The list so far; its capacity is how many are kept
 * @param p - The pull to add, if it is strong enough
 * @returns []pull - The list with p in its place, or as it was
 */
func strongest(list []pull, p pull) []pull {
	if cap(list) == 0 {
		return list
	}
	at := len(list)
	for at > 0 && list[at-1].pull < p.pull {
		at--
	}
	if at == cap(list) {
		return list
	}
	if len(list) < cap(list) {
		list = append(list, pull{})
	}
	copy(list[at+1:], list[at:])
	list[at] = p
	return list
}

/**
 * BuildNetwork - Works out the routes between a set of airports
 *
 * Every route has a hub at one end at least; a set with fewer than two
 * hubs has no routes.
 *
 * @param s - The airports
 * @param weight - How much traffic each draws; nil = by size alone
 * @param airborne - About how many flights should be in the air at once
 *                   over the whole world: sets how many fly each route
 * @returns *Network - The routes, in a fixed order for a given input
 */
func BuildNetwork(s *Set, weight func(a *Airport) float64, airborne float64) *Network {
	n := &Network{Airports: s}
	all := s.All()
	hubs := s.Count(Hub) // the list is hubs first
	if hubs < 2 {
		return n
	}

	w := make([]float64, len(all))
	for i := range all {
		base := 1.0
		if weight != nil {
			base = math.Max(weight(&all[i]), 0)
		}
		// Nobody lives beside some airports (an island, a desert): they
		// still have flights.
		// And ten times the people is not ten times the flights: how
		// many live nearby counts only a little (peopleCount).
		w[i] = math.Pow(base+emptyPlace, peopleCount) * sizeShare[all[i].Size]
		if gateways[all[i].IATA] {
			w[i] *= gatewayPull
		}
	}
	// Airports that stand together share the traffic of the one place
	// they serve: a city with four airports does not fly four times as
	// much as a city with one.
	crowd := make([]float64, len(all))
	for i := range all {
		for j := range all {
			if dot(all[i].at, all[j].at) > sameCity {
				crowd[i] += w[j]
			}
		}
	}
	for i := range w {
		// A main gateway keeps its own: it is the city's front door,
		// and the others share what is left.
		if crowd[i] > 0 && !gateways[all[i].IATA] {
			w[i] *= math.Sqrt(w[i] / crowd[i])
		}
	}

	demand := map[[2]int]float64{}
	km := map[[2]int]float64{}
	for i := range all {
		nearRoom, farRoom := linksNear[all[i].Size], linksFar[all[i].Size]
		if gateways[all[i].IATA] {
			nearRoom, farRoom = gatewayNear, gatewayFar
		}
		near := make([]pull, 0, nearRoom)
		far := make([]pull, 0, farRoom)
		for h := 0; h < hubs; h++ {
			if h == i {
				continue
			}
			d := kmBetween(all[i].at, all[h].at)
			if d < minRouteKm {
				continue
			}
			p := pull{h, d, w[i] * w[h] / (d + 300)}
			near = strongest(near, p)
			if d >= farKm {
				far = strongest(far, p)
			}
		}
		for _, p := range append(near, far...) {
			key := [2]int{min(i, p.hub), max(i, p.hub)}
			demand[key], km[key] = p.pull, p.km
		}
	}

	for key, d := range demand {
		n.Routes = append(n.Routes, Route{A: key[0], B: key[1], Km: km[key], PerDay: d})
	}
	sort.Slice(n.Routes, func(a, b int) bool {
		if n.Routes[a].A != n.Routes[b].A {
			return n.Routes[a].A < n.Routes[b].A
		}
		return n.Routes[a].B < n.Routes[b].B
	})

	// Turn pull into flights a day. Square-rooted first: pull between
	// the biggest cities is thousands of times that of a small pair, and
	// flights are not. Then scaled so the sky holds about `airborne`.
	inAir := func(scale float64) (total float64) {
		for _, r := range n.Routes {
			perDay := math.Min(math.Sqrt(r.PerDay)*scale, maxPerDay)
			total += 2 * perDay * FlightTime(r.Km).Hours() / 24
		}
		return total
	}
	scale := 1.0
	if base := inAir(1); base > 0 {
		scale = airborne / base
	}
	// The cap holds some routes back; a few rounds make up for it.
	for i := 0; i < 8; i++ {
		if got := inAir(scale); got > 0 {
			scale *= airborne / got
		}
	}
	for i := range n.Routes {
		n.Routes[i].PerDay = math.Min(math.Sqrt(n.Routes[i].PerDay)*scale, maxPerDay)
	}
	return n
}
