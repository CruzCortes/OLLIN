// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Unprojection: tests
//
// The centre cell, the rim, cells off the globe, the round trip through
// the renderer's own projection, and the cap of the Earth in view.

package globe

import (
	"math"
	"testing"
)

// TestUnprojectCentre: the centre cell shows exactly the centre coordinate.
func TestUnprojectCentre(t *testing.T) {
	cfg := NewConfig(120, 40)
	cfg.RotationX, cfg.RotationY = 0.4, 1.3

	wantLat, wantLon := CenterCoord(cfg)
	lat, lon, edge, ok := NewUnprojector(cfg).At(cfg.CenterX, cfg.CenterY)
	if !ok || edge {
		t.Fatalf("centre cell: ok=%v edge=%v", ok, edge)
	}
	if math.Abs(lat-wantLat) > 1e-9 || math.Abs(lon-wantLon) > 1e-9 {
		t.Errorf("centre = (%.6f, %.6f), want (%.6f, %.6f)", lat, lon, wantLat, wantLon)
	}
}

// TestUnprojectInvertsProjection: project a place the way the renderer
// does, unproject the cell it lands in, and arrive back within three
// cells of where we started. This is what keeps shaded areas and drawn
// outlines in agreement.
func TestUnprojectInvertsProjection(t *testing.T) {
	cfg := NewConfig(160, 50)
	cfg.RotationX, cfg.RotationY = 0.35, -2.1
	un := NewUnprojector(cfg)
	cell := DegreesPerCell(cfg)

	cLat, cLon := CenterCoord(cfg)
	for _, d := range [][2]float64{{0, 0}, {10, 15}, {-20, 30}, {35, -40}, {-30, -25}} {
		lat, lon := cLat+d[0], cLon+d[1]

		x, y, z := sphericalToCartesian(lat*math.Pi/180, -lon*math.Pi/180)
		x, y, z = rotate3D(x, y, z, cfg.RotationX, cfg.RotationY)
		if z <= 0.2 {
			t.Fatalf("test point (%.0f, %.0f) is not on the near side", lat, lon)
		}
		sx := int(x*cfg.Radius) + cfg.CenterX
		sy := int(-y*cfg.Radius*0.5) + cfg.CenterY

		gotLat, gotLon, _, ok := un.At(sx, sy)
		if !ok {
			t.Fatalf("(%.0f, %.0f) landed off the globe", lat, lon)
		}
		// A cell is one column wide and two tall, and foreshortened toward
		// the limb; three cells of slack covers every test point.
		tol := 3 * cell / z
		dLon := math.Mod(gotLon-lon+540, 360) - 180
		if math.Abs(gotLat-lat) > tol || math.Abs(dLon)*math.Cos(lat*math.Pi/180) > tol {
			t.Errorf("(%.1f, %.1f) came back as (%.1f, %.1f), tolerance %.1f°", lat, lon, gotLat, gotLon, tol)
		}
	}
}

// TestUnprojectEdges: the screen's corner is off the globe; a cell on the
// rim is on it, and flagged as the edge.
func TestUnprojectEdges(t *testing.T) {
	cfg := NewConfig(120, 40)
	un := NewUnprojector(cfg)

	if _, _, _, ok := un.At(0, 0); ok {
		t.Error("the screen corner is reported as on the globe")
	}
	rimX := cfg.CenterX + int(cfg.Radius)
	if _, _, edge, ok := un.At(rimX, cfg.CenterY); !ok || !edge {
		t.Errorf("rim cell: ok=%v edge=%v, want both true", ok, edge)
	}
}

// TestVisibleCap: the whole near hemisphere zoomed out, a small cap zoomed in.
func TestVisibleCap(t *testing.T) {
	cfg := NewConfig(120, 40)
	if got := VisibleCap(cfg); got != math.Pi/2 {
		t.Errorf("zoom 1 cap = %.3f rad, want the hemisphere", got)
	}
	cfg.Radius = cfg.BaseRadius * 20
	if got := VisibleCap(cfg); got >= math.Pi/8 {
		t.Errorf("zoom 20 cap = %.3f rad, want a small cap", got)
	}
}
