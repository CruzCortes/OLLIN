// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Airports
//
// The world's airports with scheduled airline flights: where each one is,
// what it is called and how big it is. This is the ground the rest of the
// aviation domain stands on: the /world=airports layer draws them
// (layer.go), and everything that moves people about the world (flights,
// and what travels with them) starts and ends at one.
//
// The list is embedded (res/data/aviation/airports.bin, built by
// cmd/airportbuild from the public-domain OurAirports list); nothing is
// fetched while OLLIN runs. The file format lives in codec.go, which both
// the builder and Load use, so the two cannot drift apart.
//
// A Set is read-only once loaded and safe to share.

package aviation

import (
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/CruzCortes/OLLIN/internal/geo"
)

// Size is how big an airport is, as its source classes it.
type Size uint8

// Biggest first: a smaller number wins a screen cell two airports share.
const (
	Hub      Size = iota // a large airport: the world's main gateways
	Regional             // a medium airport with airline flights
	Local                // a small airport with airline flights
	sizes
)

// String names the size in words; a size out of range is just "airport".
func (s Size) String() string {
	return [...]string{"hub", "regional airport", "local airport", "airport"}[min(s, sizes)]
}

// Airport is one airport.
type Airport struct {
	IATA    string // the three letters on a ticket ("JFK"); always set
	ICAO    string // the four pilots use ("KJFK"); "" when it has none
	Size    Size
	Lat     float64 // degrees, north positive
	Lon     float64 // degrees, east positive
	Metres  int     // height above the sea
	Country string  // ISO 3166 two-letter code ("US")
	City    string  // the place it serves; may be ""
	Name    string

	at [3]float64 // the same place as a unit vector
}

// Set is every airport.
type Set struct {
	all    []Airport      // biggest first, then by code
	byCode map[string]int // IATA and ICAO, upper case -> position in all
	count  [sizes]int
}

/**
 * FromAirports - Builds a set from a list of airports
 *
 * An airport without a three-letter code, or of no known size, is left
 * out, and of two with the same code the bigger is kept. Codes are put in
 * upper case and must then be plain letters and digits (an ICAO code that
 * is not is dropped, the airport kept), and text is stripped of anything
 * that is not printable: what is drawn on screen never carries a control
 * character, whoever made the list. The list itself is not changed.
 *
 * @param list - The airports, in any order
 * @returns *Set - The set, sorted biggest first and then by code
 */
func FromAirports(list []Airport) *Set {
	s := &Set{byCode: make(map[string]int, 2*len(list))}
	sorted := append([]Airport(nil), list...)
	for i := range sorted {
		sorted[i].IATA, sorted[i].ICAO = strings.ToUpper(sorted[i].IATA), strings.ToUpper(sorted[i].ICAO)
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Size != sorted[j].Size {
			return sorted[i].Size < sorted[j].Size
		}
		return sorted[i].IATA < sorted[j].IATA
	})
	for _, a := range sorted {
		if len(a.IATA) != 3 || !plain(a.IATA) || a.Size >= sizes {
			continue
		}
		if !plain(a.ICAO) {
			a.ICAO = ""
		}
		a.Country, a.City, a.Name = printable(a.Country), printable(a.City), printable(a.Name)
		if _, dup := s.byCode[a.IATA]; dup {
			continue
		}
		a.at = geo.UnitVector(a.Lat, a.Lon)
		s.byCode[a.IATA] = len(s.all)
		if a.ICAO != "" {
			if _, taken := s.byCode[a.ICAO]; !taken {
				s.byCode[a.ICAO] = len(s.all)
			}
		}
		s.all = append(s.all, a)
		s.count[a.Size]++
	}
	return s
}

// All lists every airport, hubs first. The slice is the set's own: read
// it, do not change it.
func (s *Set) All() []Airport { return s.all }

// Len is how many airports there are.
func (s *Set) Len() int { return len(s.all) }

// Count is how many airports of one size there are.
func (s *Set) Count(size Size) int {
	if size >= sizes {
		return 0
	}
	return s.count[size]
}

/**
 * Find - Looks an airport up by its code
 * @param code - IATA ("jfk") or ICAO ("kjfk"), in any case
 * @returns *Airport - The airport; nil when no airport has the code
 * @returns bool - Whether an airport has the code
 */
func (s *Set) Find(code string) (*Airport, bool) {
	i, ok := s.byCode[strings.ToUpper(strings.TrimSpace(code))]
	if !ok {
		return nil, false
	}
	return &s.all[i], true
}

// earthKm is the Earth's mean radius, in kilometres.
const earthKm = 6371.0

/**
 * Nearest - Finds the airport closest to a place
 *
 * @param lat, lon - The place, degrees
 * @param biggest - Leave out airports smaller than this (Local = any)
 * @returns *Airport - The nearest; nil when the set has none that big
 * @returns km - How far away it is, in kilometres; 0 with no airport
 */
func (s *Set) Nearest(lat, lon float64, biggest Size) (*Airport, float64) {
	here := geo.UnitVector(lat, lon)
	best, bestDot := -1, -2.0
	for i := range s.all {
		a := &s.all[i]
		if a.Size > biggest {
			break // sorted by size: nothing after is big enough
		}
		if d := dot(a.at, here); d > bestDot {
			best, bestDot = i, d
		}
	}
	if best < 0 {
		return nil, 0
	}
	return &s.all[best], earthKm * math.Acos(math.Min(math.Max(bestDot, -1), 1))
}

// plain reports whether a code is only A to Z and digits.
func plain(code string) bool {
	for _, r := range code {
		if !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// printable drops every character that is not printable.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r == unicode.ReplacementChar || !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)
}

// dot is the dot product: for two places, the cosine of the angle between.
func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
