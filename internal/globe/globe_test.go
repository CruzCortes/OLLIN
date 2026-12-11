// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Globe Renderer: tests
//
// The turntable rotation and its inverse (the centre of the view, no roll,
// the rotation a teleport sets), the zoom at which a feature appears, and
// the fast drawing path against the fallback it replaces.

package globe

import (
	"math"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/res"
)

// TestLODGate: a feature with a MinZoom is hidden when zoomed out and
// drawn once the zoom passes it.
func TestLODGate(t *testing.T) {
	cfg := NewConfig(100, 50) // zoom 1.0 (Radius == BaseRadius)

	// A small box at the front-centre of the default view (~17°N, 90°W).
	f := geo.Feature{
		MinZoom:  2.5,
		BBox:     [4]float64{-95, 12, -85, 22},
		Centroid: [2]float64{-90, 17},
		Geometry: [][][][]float64{{{{-95, 12}, {-85, 12}, {-85, 22}, {-95, 22}, {-95, 12}}}},
	}

	ink := func(g [][]rune) int {
		n := 0
		for _, row := range g {
			for _, r := range row {
				if r != ' ' {
					n++
				}
			}
		}
		return n
	}

	if got, base := ink(Grid(cfg, []geo.Feature{f})), ink(Grid(cfg)); got != base {
		t.Errorf("feature drawn at zoom 1.0 despite MinZoom 2.5 (%d vs %d)", got, base)
	}

	cfg.Radius = cfg.BaseRadius * 3 // zoom 3.0
	if got, base := ink(Grid(cfg, []geo.Feature{f})), ink(Grid(cfg)); got <= base {
		t.Errorf("feature not drawn at zoom 3.0 (%d vs %d)", got, base)
	}
}

// TestCenterCoordRoundTrip: CenterCoord is the exact inverse of the
// renderer's projection. The place it reports, projected forward with the
// same rotation, lands at the centre of the screen facing the viewer:
// view-space (0, 0, 1).
func TestCenterCoordRoundTrip(t *testing.T) {
	cases := []struct{ rotX, rotY float64 }{
		{0.3, 0.0},
		{0.3, 1.0},
		{0.0, 0.0},
		{-0.7, 2.5},
		{1.2, -3.0},
		{0.5, 6.28},
	}

	for _, c := range cases {
		cfg := Config{RotationX: c.rotX, RotationY: c.rotY}
		lat, lon := CenterCoord(cfg)

		// Forward-project exactly as drawFeature does.
		internalLon := -lon * math.Pi / 180
		latRad := lat * math.Pi / 180
		x, y, z := sphericalToCartesian(latRad, internalLon)
		ox, oy, oz := rotate3D(x, y, z, c.rotX, c.rotY)

		if math.Abs(ox) > 1e-9 || math.Abs(oy) > 1e-9 || math.Abs(oz-1) > 1e-9 {
			t.Errorf("rotX=%.3f rotY=%.3f -> lat=%.4f lon=%.4f projected to (%.6f,%.6f,%.6f), want (0,0,1)",
				c.rotX, c.rotY, lat, lon, ox, oy, oz)
		}
	}
}

// TestNoRoll: the turntable property. A small step due north from the
// centre projects straight up the screen at ANY yaw. Drift to the side
// here is the roll that applying pitch before yaw would produce.
func TestNoRoll(t *testing.T) {
	const delta = 0.01 // radians (~0.57°) northward step
	for _, rotY := range []float64{0, 0.5, 1.5, 3.0, 4.7, 6.0} {
		cfg := Config{RotationX: 0.3, RotationY: rotY}
		lat, lon := CenterCoord(cfg)

		latRad := (lat + delta*180/math.Pi) * math.Pi / 180
		internalLon := -lon * math.Pi / 180
		x, y, z := sphericalToCartesian(latRad, internalLon)
		ox, oy, _ := rotate3D(x, y, z, cfg.RotationX, cfg.RotationY)

		// No roll => no horizontal drift; north must move up (oy > 0).
		if math.Abs(ox) > 1e-6 {
			t.Errorf("rotY=%.2f: north step drifted horizontally by %.3e (roll!)", rotY, ox)
		}
		if oy <= 0 {
			t.Errorf("rotY=%.2f: north step did not move up (oy=%.4f)", rotY, oy)
		}
	}
}

// TestLinearMapping: the centre latitude is RotationX and the centre
// longitude is -90° less RotationY.
func TestLinearMapping(t *testing.T) {
	cfg := Config{RotationX: 0.5, RotationY: 0.4}
	lat, lon := CenterCoord(cfg)

	wantLat := 0.5 * 180 / math.Pi
	wantLon := -90 - 0.4*180/math.Pi
	if math.Abs(lat-wantLat) > 1e-6 {
		t.Errorf("lat = %.6f, want %.6f", lat, wantLat)
	}
	if math.Abs(lon-wantLon) > 1e-6 {
		t.Errorf("lon = %.6f, want %.6f", lon, wantLon)
	}
}

// TestTargetRotation: the rotation /tp sets to centre a place. With
// RotationX = lat·π/180 and RotationY = (-90-lon)·π/180, CenterCoord
// reports exactly that place.
func TestTargetRotation(t *testing.T) {
	cases := []struct{ lat, lon float64 }{
		{23.6, -102.5}, // Mexico
		{39.9, -86.3},  // Indiana
		{24.0, 45.0},   // Saudi Arabia
		{-25.0, 134.0}, // Australia
		{51.5, -0.1},   // London
		{-33.9, 151.2}, // Sydney
	}
	for _, c := range cases {
		cfg := Config{
			RotationX: c.lat * math.Pi / 180,
			RotationY: (-90 - c.lon) * math.Pi / 180,
		}
		lat, lon := CenterCoord(cfg)
		if math.Abs(lat-c.lat) > 1e-6 || math.Abs(lon-c.lon) > 1e-6 {
			t.Errorf("target (%.2f, %.2f) -> center (%.6f, %.6f)", c.lat, c.lon, lat, lon)
		}
	}
}

// TestCenterCoordBaseline: the view the app opens on is 17.19°N, 90°W.
func TestCenterCoordBaseline(t *testing.T) {
	cfg := Config{RotationX: 0.3, RotationY: 0.0}
	lat, lon := CenterCoord(cfg)
	if math.Abs(lat-17.1887) > 1e-3 {
		t.Errorf("baseline lat = %.4f, want ~17.1887", lat)
	}
	if math.Abs(lon-(-90.0)) > 1e-3 {
		t.Errorf("baseline lon = %.4f, want -90.0", lon)
	}
}

// TestIndexedDrawMatchesFallback: the fast path (precomputed unit vectors,
// bounding-cap culling) must draw the same picture as converting every
// coordinate on the spot.
//
// Vertex for vertex the two are compared with culling out of the way, and
// must agree exactly. Culling is then checked separately: the fast cull may
// keep MORE than the fallback's corner-based one (which wrongly hides
// Antarctica whenever all four corners of its bounding box are on the far
// side) but must never drop a cell the fallback drew.
func TestIndexedDrawMatchesFallback(t *testing.T) {
	indexed, err := geo.LoadFeatures(res.Countries)
	if err != nil {
		t.Fatal(err)
	}
	plain := make([]geo.Feature, len(indexed))
	for i, f := range indexed {
		f.Unit = nil // forces the fallback path
		plain[i] = f
	}

	views := []struct{ rotX, rotY, zoom float64 }{
		{0.3, 0, 1}, {0.42, 0.2, 3}, {-0.6, 2.5, 6}, {0.85, -1.75, 12}, {1.2, 4.0, 20}, {-1.3, 1.0, 1},
	}
	for _, v := range views {
		cfg := NewConfig(160, 50)
		cfg.RotationX, cfg.RotationY = v.rotX, v.rotY
		cfg.Radius = cfg.BaseRadius * v.zoom
		cfg.ShowGrid, cfg.ShowOutline = false, false

		// Same vertices, same lines: draw every feature with both paths,
		// bypassing the cull.
		fr := newFrame(cfg)
		blank := func() [][]rune {
			g := make([][]rune, cfg.Height)
			for y := range g {
				g[y] = make([]rune, cfg.Width)
				for x := range g[y] {
					g[y][x] = ' '
				}
			}
			return g
		}
		fast, slow := blank(), blank()
		for i := range indexed {
			fr.drawFeature(fast, &indexed[i])
			fr.drawFeature(slow, &plain[i])
		}
		for y := range slow {
			if string(fast[y]) != string(slow[y]) {
				t.Errorf("view %+v row %d: fast and fallback drawing differ", v, y)
				break
			}
		}

		// The fast cull never hides what the fallback cull shows.
		culledFast, culledSlow := Grid(cfg, indexed), Grid(cfg, plain)
		for y := range culledSlow {
			for x := range culledSlow[y] {
				if culledSlow[y][x] != ' ' && culledFast[y][x] == ' ' {
					t.Fatalf("view %+v: cell (%d,%d) is drawn by the fallback and culled by the fast path", v, x, y)
				}
			}
		}
	}
}
