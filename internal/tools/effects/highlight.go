// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Highlight Effect
//
// The side-effect emitted by /tp ... -highlight: asks the caller to make
// one place stand out — its outline in white, everything else on the globe
// dulled. It is a pointer, not a setting: the caller drops it as soon as
// the user moves or zooms the globe.
//
// The place is named by the parts the tool resolved ("usa", "indiana"),
// not carried as a feature: the caller resolves them through the same
// gazetteer and so gets the same feature.

package effects

// HighlightEffect asks the caller to make one place stand out.
type HighlightEffect struct {
	Place []string // country[, state], as given to the gazetteer
	Label string   // display name of the place ("Indiana, United States of America")
}

func (HighlightEffect) isEffect() {}
