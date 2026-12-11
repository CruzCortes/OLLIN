// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Quake Effect
//
// The side-effect emitted by /destruction=quake: asks the caller to shake
// the Earth at a place. The caller owns the animation and what is left
// behind (internal/world/ruin); the effect carries only where and how
// hard.

package effects

import "time"

// QuakeEffect asks the caller to start an earthquake.
type QuakeEffect struct {
	Here      bool    // true = wherever the view is centred; Lat/Lon unused
	Lat, Lon  float64 // epicentre in degrees
	Magnitude float64 // moment magnitude
	Label     string  // display name of the place ("Oaxaca, Mexico"); "" for Here

	// Stay means the view is not to move for this one: the tool sent no
	// flight with it, and the earthquake does not wait for one.
	Stay bool
	// After is how long from now the ground starts to move (0 = at once,
	// or on arrival when a flight goes with it). A list of earthquakes
	// given all at once, each with its own After, plays in order.
	After time.Duration
}

func (QuakeEffect) isEffect() {}
