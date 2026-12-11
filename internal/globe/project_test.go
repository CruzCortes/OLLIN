// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Projection: tests
//
// A cell's place must project back to that cell or one beside it, and the
// far side of the Earth to no cell at all.

package globe

import (
	"math"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/geo"
)

// TestProjectorUndoesUnprojector: every cell on the face of a zoomed view
// unprojects to a place that projects back within one cell of it, and the
// point opposite the centre of the view projects to nothing.
func TestProjectorUndoesUnprojector(t *testing.T) {
	cfg := NewConfig(120, 40)
	cfg.RotationX, cfg.RotationY = 0.6, -1.9
	cfg.Radius = cfg.BaseRadius * 3
	un, pr := NewUnprojector(cfg), NewProjector(cfg)

	checked := 0
	for y := 0; y < cfg.Height; y++ {
		for x := 0; x < cfg.Width; x++ {
			lat, lon, edge, ok := un.At(x, y)
			if !ok || edge {
				continue
			}
			gx, gy, ok := pr.Vec(geo.UnitVector(lat, lon))
			if !ok || math.Abs(float64(gx-x)) > 1 || math.Abs(float64(gy-y)) > 1 {
				t.Fatalf("cell (%d,%d) -> %.3f,%.3f -> (%d,%d) ok=%v", x, y, lat, lon, gx, gy, ok)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("no cell was on the globe")
	}

	// The far side is not on screen.
	lat, lon := CenterCoord(cfg)
	if _, _, ok := pr.Vec(geo.UnitVector(-lat, lon+180)); ok {
		t.Error("the far side of the Earth projected onto the screen")
	}
}
