// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Restore Effect
//
// The side-effect emitted by /destruction=reset: asks the caller to put
// the world back as it was — every scar gone, every light back on,
// anything still happening stopped.

package effects

// RestoreEffect asks the caller to undo everything /destruction has done.
type RestoreEffect struct{}

func (RestoreEffect) isEffect() {}
