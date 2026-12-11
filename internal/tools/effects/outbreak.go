// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Outbreak Effect
//
// What /destruction=virus asks of the app: start an outbreak somewhere
// (or add a place to the one running), or change how fast its time
// runs. Ending it is /destruction=reset (RestoreEffect).

package effects

// OutbreakOp is what to do to the outbreak.
type OutbreakOp int

const (
	OutbreakStart OutbreakOp = iota // start one, or add a place to the one running
	OutbreakSpeed                   // change how fast its time runs
)

// OutbreakEffect asks the caller to change the outbreak.
type OutbreakEffect struct {
	Op OutbreakOp

	// Start: where. Here means the middle of the view, whatever Lat and
	// Lon say.
	Lat, Lon float64
	Here     bool
	Label    string // the place in words, for what the app says back
	// Place is a country (and state) as the tool was given it, for a
	// start somewhere named: the app starts it where most of that
	// place's people live, not at its middle.
	Place []string

	// Start: the disease. Zero leaves the usual figure; Strain reports
	// whether either was asked for.
	R0     float64
	Lethal float64 // share who die, 0..1
	Strain bool
	// LethalSet tells a Lethal of zero that was asked for from one that
	// was not given.
	LethalSet bool

	// Speed is a speed's name; "" leaves it (Start: the usual one for a
	// new outbreak).
	Speed string
}

func (OutbreakEffect) isEffect() {}
