// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// World Layer Contract
//
// A LAYER is one named thing drawn on the Earth that can be switched on or
// off: the day/night cycle, elevation, airports, flights. The
// distinction that keeps the vocabulary clean:
//
//   globe  the INSTRUMENT — projection, rotation, zoom, grid lines, rim.
//   world  the CONTENT    — what exists on the planet and is shown on it.
//
// This file is the descriptive half of the contract: identity and wording.
// It is pure data so every surface (the /world tool, whose description
// and listings are generated from it, and the look report in
// internal/tools/systemtools) can describe a layer without knowing how it
// is drawn. Drawing lives with each layer's own domain folder
// (internal/world/sky for the day/night cycle).

package core

// Layer describes one switchable world layer.
type Layer struct {
	ID          string   // canonical name, lowercase ("daynight")
	Aliases     []string // short forms accepted anywhere the ID is ("dnc")
	Title       string   // display name ("Day/night cycle")
	Description string   // one line for listings and the tool catalog

	// Variants are the narrower ways the layer can be shown, each asked
	// for with a flag ("/world=faults -main"). None for most layers. With
	// no flag a layer is shown whole.
	Variants []Variant

	// Status optionally reports a live fact about the layer while it is on
	// ("sun overhead 22.1°S 47.3°W"). Nil when the layer has nothing to say.
	Status func() string
}

// Variant is one narrower way of showing a layer.
type Variant struct {
	Name    string   // the flag, without its dash ("main")
	Aliases []string // other flags that mean the same ("major")
	Title   string   // what it shows, for the status line ("plate boundaries only")
}

// VariantNamed finds one of the layer's variants by its flag or an alias.
func (l Layer) VariantNamed(flag string) (Variant, bool) {
	for _, v := range l.Variants {
		if v.Name == flag {
			return v, true
		}
		for _, a := range v.Aliases {
			if a == flag {
				return v, true
			}
		}
	}
	return Variant{}, false
}

// State is a layer together with whether it is currently on, and which
// variant of it is showing ("" = the whole layer).
type State struct {
	Layer
	On      bool
	Variant string
}
