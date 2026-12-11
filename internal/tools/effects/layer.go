// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Layer Effect
//
// The side-effect emitted by the /world tool (internal/tools/worldtools):
// asks the caller to switch one world layer on or off. The effect always
// carries the ABSOLUTE state the layer must end up in (the tool resolves
// a toggle before emitting), so applying it twice is the same as applying
// it once. The variant to show is carried the same way: "" is the whole
// layer. The TUI owns everything visual about the switch (fade,
// heartbeat).

package effects

// LayerEffect asks the caller to switch a world layer on or off.
type LayerEffect struct {
	ID string // canonical layer name ("daynight")
	On bool   // the state the layer must end up in
	// Variant is which narrower form of the layer to show (the Name of
	// a Variant in internal/world/core, "main"); "" = the whole layer.
	// Applied when the layer is switched on; ignored when it is switched
	// off.
	Variant string
}

func (LayerEffect) isEffect() {}
