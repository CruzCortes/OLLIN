// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// The World's Main Gateways
//
// The airports the world's traffic turns on, by hand.
//
// The airport list says how big an airport is in three classes and
// nothing about how many people use it: Atlanta and a quiet provincial
// "large airport" look the same. Counting the people who live nearby
// does not settle it either (it makes Dhaka the busiest airport on
// Earth). So the simulated routes (network.go) are told which airports
// are the main gateways: about eighty that are, year after year, among
// the world's busiest or the main way into their part of the world.
//
// It is a list of names, not of figures: no passenger counts are kept
// here or claimed. It only matters to the simulated source; a real
// flight source brings its own traffic.

package aviation

// gatewayPull is how many times the weight of another airport of its
// size, with the same surroundings, a main gateway is given.
const gatewayPull = 5.0

// gateways are the main gateways, by IATA code, grouped by region.
var gateways = codes(
	// North America
	"ATL", "DFW", "DEN", "ORD", "LAX", "JFK", "LAS", "MCO", "MIA", "CLT",
	"SEA", "PHX", "EWR", "SFO", "IAH", "BOS", "MSP", "DTW", "YYZ", "YVR",
	"MEX", "CUN",
	// Central and South America
	"GRU", "BOG", "SCL", "LIM", "EZE", "PTY",
	// Europe
	"LHR", "CDG", "AMS", "FRA", "MAD", "BCN", "IST", "FCO", "MUC", "LGW",
	"ZRH", "VIE", "CPH", "DUB", "LIS", "SVO",
	// Middle East and Africa
	"DXB", "DOH", "AUH", "JED", "RUH", "TLV", "CAI", "JNB", "ADD", "NBO",
	"LOS", "CMN",
	// Asia and the Pacific
	"HND", "NRT", "ICN", "PEK", "PKX", "PVG", "CAN", "SZX", "CTU", "HKG",
	"TPE", "SIN", "BKK", "KUL", "CGK", "MNL", "SGN", "DEL", "BOM", "BLR",
	"SYD", "MEL", "AKL",
)

// codes makes a set of airport codes for looking one up.
func codes(list ...string) map[string]bool {
	set := make(map[string]bool, len(list))
	for _, c := range list {
		set[c] = true
	}
	return set
}
