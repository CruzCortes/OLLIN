// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Flight Effect
//
// Asks the app to change the air traffic: launch a flight, send one
// somewhere else, declare an emergency on one, change how fast flight
// time runs, forget every tracked flight, or empty the movement ledger.
// /flight checks that the request makes sense and says what will happen;
// the app is what does it.

package effects

// FlightOp is what to do to the air traffic.
type FlightOp uint8

const (
	FlightLaunch      FlightOp = iota // a new flight From -> To, leaving now
	FlightDivert                      // flight ID goes to To instead
	FlightEmergency                   // flight ID goes to the nearest airport
	FlightPace                        // flight time runs at Pace from now on
	FlightClear                       // forget every tracked flight
	FlightLedgerReset                 // empty the record of who went where
)

// FlightEffect is one change to the air traffic.
type FlightEffect struct {
	Op       FlightOp
	ID       string // the flight, for FlightDivert and FlightEmergency
	From, To string // airport codes
	Pace     string // a pace's name ("fast"), for FlightPace
}

func (FlightEffect) isEffect() {}
