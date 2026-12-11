// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Geometry Math: tests
//
// Area, bounding box and centroid checked on squares whose answers are
// known without the formulas.

package geo

import (
	"math"
	"testing"
)

// TestAreaUnitSquare: one degree each way at the equator is about
// 12,400 km² (a degree is about 111 km).
func TestAreaUnitSquare(t *testing.T) {
	square := [][][][]float64{{{{0, 0}, {1, 0}, {1, 1}, {0, 1}, {0, 0}}}}
	got := AreaKm2(square)
	want := 111.32 * 111.32 // ~12,392 km²
	if math.Abs(got-want)/want > 0.05 {
		t.Errorf("unit square area = %.1f km², want ~%.1f (±5%%)", got, want)
	}
}

// TestAreaWithHole: a hole is taken off the outer ring's area.
func TestAreaWithHole(t *testing.T) {
	outer := [][]float64{{0, 0}, {2, 0}, {2, 2}, {0, 2}, {0, 0}}
	hole := [][]float64{{0.5, 0.5}, {1.5, 0.5}, {1.5, 1.5}, {0.5, 1.5}, {0.5, 0.5}}
	solid := AreaKm2([][][][]float64{{outer}})
	withHole := AreaKm2([][][][]float64{{outer, hole}})
	if !(withHole < solid) {
		t.Errorf("area with hole (%.1f) should be less than solid (%.1f)", withHole, solid)
	}
}

// TestBBoxAndCentroid: a square about the origin has its corners for a
// box and the origin for a centroid.
func TestBBoxAndCentroid(t *testing.T) {
	square := [][][][]float64{{{{-10, -5}, {10, -5}, {10, 5}, {-10, 5}, {-10, -5}}}}
	bb := BBox(square)
	if bb != [4]float64{-10, -5, 10, 5} {
		t.Errorf("bbox = %v, want [-10 -5 10 5]", bb)
	}
	c := Centroid(square)
	if math.Abs(c[0]) > 1e-9 || math.Abs(c[1]) > 1e-9 {
		t.Errorf("centroid = %v, want ~[0 0]", c)
	}
}
