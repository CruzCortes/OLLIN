// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Outbreak: The Disease
//
// What is spreading, in four numbers. Made up: no real disease is
// modelled, and none of these is a forecast.

package outbreak

import "fmt"

// Disease is what spreads.
type Disease struct {
	// R0 is how many people one sick person infects where nobody has
	// had it yet.
	R0 float64
	// Lethal is the share of those who catch it that die of it, 0..1.
	Lethal float64
	// Incubation is the days from catching it to passing it on.
	Incubation float64
	// Infectious is the days somebody passes it on for.
	Infectious float64
}

// The limits a disease is kept within.
const (
	MinR0     = 1.1 // below 1 an outbreak dies out by itself
	MaxR0     = 18  // measles, the most catching disease known
	MaxLethal = 0.9 // the largest share that may die of it
)

// Default is the disease when nothing else is asked for: catching
// enough to cross the world, and deadly to one in a hundred.
func Default() Disease {
	return Disease{R0: 3, Lethal: 0.01, Incubation: 3, Infectious: 5}
}

// Check reports what is wrong with a disease, in words; nil for nothing.
func (d Disease) Check() error {
	switch {
	case !(d.R0 >= MinR0 && d.R0 <= MaxR0):
		return fmt.Errorf("r0 must be %g to %g", MinR0, float64(MaxR0))
	case !(d.Lethal >= 0 && d.Lethal <= MaxLethal):
		return fmt.Errorf("lethal must be 0 to %g percent", MaxLethal*100)
	case !(d.Incubation > 0 && d.Infectious > 0):
		return fmt.Errorf("incubation and infectious days must be more than 0")
	}
	return nil
}

// Says describes the disease in a few words.
func (d Disease) Says() string {
	return fmt.Sprintf("each case infects %g others, %g%% die of it", d.R0, round(d.Lethal*100, 2))
}

// round rounds a number that is not negative to so many decimal places.
func round(x float64, places int) float64 {
	p := 1.0
	for i := 0; i < places; i++ {
		p *= 10
	}
	return float64(int64(x*p+0.5)) / p
}
