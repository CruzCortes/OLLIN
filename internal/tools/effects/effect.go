// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Effect Contract
//
// What a tool asks the app to do. A tool knows nothing of the screen, so
// it describes the change as data; the TUI switches on the effect's type
// and makes the change. A TeleportEffect, for one, becomes an eased turn
// and zoom of the globe.
//
// This package is data only, one effect to a file (teleport.go holds
// TeleportEffect, quake.go holds QuakeEffect, and so on). To add an
// effect: give it a file here with the isEffect() marker, then handle it
// in the TUI's effect switch (internal/tui/app.go, applyEffects).

package effects

// Effect is one thing a tool asks of the app. The unexported isEffect
// marker keeps the set of effects to this package.
type Effect interface{ isEffect() }
