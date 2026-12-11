// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Strike Effect
//
// The side-effect emitted by /destruction=nuke: asks the caller to launch
// a missile from one place at another. The caller owns everything that is
// seen — the camera following the missile, the flight, the explosion and
// what is left behind (internal/world/ruin); the effect carries only
// where from, where to and how big.

package effects

// StrikeEffect asks the caller to launch a missile.
type StrikeEffect struct {
	FromHere         bool    // true = launched from the centre of the view
	FromLat, FromLon float64 // launch site in degrees
	FromLabel        string  // its display name; "" for FromHere

	Here     bool    // true = the target is the centre of the view
	Lat, Lon float64 // target in degrees
	Label    string  // its display name; "" for Here

	Km float64 // how far the ruin reaches
}

func (StrikeEffect) isEffect() {}
