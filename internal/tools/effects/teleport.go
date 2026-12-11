// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Teleport Effect
//
// The side-effect emitted by the /tp tool (internal/tools/maptools): asks
// the caller to animate the globe to a target location. The effect carries
// only the destination; the TUI owns the animation (current position,
// easing, cancellation on user input).

package effects

// TeleportEffect asks the caller to animate the globe to a target location.
type TeleportEffect struct {
	Lat, Lon float64 // target center coordinate in degrees
	Zoom     float64 // target zoom level; 0 keeps the current zoom
	Label    string  // display name of the destination ("Durango, Mexico")
}

func (TeleportEffect) isEffect() {}
