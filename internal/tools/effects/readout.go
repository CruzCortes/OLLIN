// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Readout Effect
//
// The side-effect emitted by /destruction=readout (internal/tools/
// ruintools): asks the caller to show or hide the population readout that
// /destruction's damage puts on screen. The figures are make-believe; when
// the earthquakes on the map stand for real ones, they are in the way.
// Absolute, like every switch: applying it twice is the same as once.

package effects

// ReadoutEffect asks the caller to show or hide the population readout.
type ReadoutEffect struct {
	On bool // the state it must end up in
}

func (ReadoutEffect) isEffect() {}
