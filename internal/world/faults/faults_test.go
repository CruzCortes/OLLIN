// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Faults: tests
//
// The embedded map loads and holds both kinds of line; an earthquake
// finds its fault and breaks the length asked for; Trace draws lines and
// labels in the right tones and keeps to the screen; Within hands over
// the right faults, cut at the date line.

package faults

import (
	"math"
	"strings"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/res"
)

// load decodes the embedded fault map, failing the test if it cannot.
func load(t *testing.T) *Set {
	t.Helper()
	s, err := Load(res.Faults)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// lengthKm is the length of a line of unit vectors along the ground.
func lengthKm(line [][3]float64) (km float64) {
	for i := 1; i < len(line); i++ {
		km += angle(line[i-1], line[i]) * earthKm
	}
	return km
}

// TestTheMapHoldsBothKinds: the embedded map has at least 100 plate
// boundaries and 5,000 other faults.
func TestTheMapHoldsBothKinds(t *testing.T) {
	major, other := load(t).Count()
	if major < 100 || other < 5000 {
		t.Errorf("%d plate-boundary lines and %d other faults; the map is short", major, other)
	}
}

// TestKnownEarthquakesFindTheirFault: a 200 km break at four famous
// epicentres falls on the right plate boundary and is 200 km long, and
// an earthquake in Kansas finds no fault within 60 km.
func TestKnownEarthquakesFindTheirFault(t *testing.T) {
	s := load(t)
	for _, c := range []struct {
		name     string
		lat, lon float64
		label    string
	}{
		{"Tohoku 2011", 38.3, 142.4, "OKHOTSK / PACIFIC"},
		{"Chile 1960", -38.2, -73.1, "NAZCA / SOUTH AMERICA"},
		{"Sumatra 2004", 3.3, 95.9, "BURMA / "}, // India or Sunda: it lies between
		{"Parkfield", 35.9, -120.4, "NORTH AMERICA / PACIFIC"},
	} {
		line, f := s.Rupture(c.lat, c.lon, 200, 200)
		if f == nil {
			t.Errorf("%s: no fault within 200 km", c.name)
			continue
		}
		if !f.Major || !strings.HasPrefix(f.Label(), c.label) {
			t.Errorf("%s: on %q (major %v), want %q", c.name, f.Label(), f.Major, c.label)
		}
		if km := lengthKm(line); math.Abs(km-200) > 2 {
			t.Errorf("%s: the break is %.0f km long, want 200", c.name, km)
		}
	}
	if line, f := s.Rupture(38.5, -98, 100, 60); f != nil { // Kansas
		t.Errorf("an earthquake in Kansas broke %q (%d points)", f.Name, len(line))
	}
}

// TestABreakIsAsLongAsAsked: on a 334 km fault a break comes out the
// length asked for, and one asked longer than the fault is the fault.
func TestABreakIsAsLongAsAsked(t *testing.T) {
	s := FromLines(Line{Name: "Long", Kind: StrikeSlip, Points: [][2]float64{{0, 0}, {0, 1}, {0, 2}, {0, 3}}})
	for _, km := range []float64{5, 60, 150} {
		line, _ := s.Rupture(0.1, 1.4, km, 100)
		if got := lengthKm(line); math.Abs(got-km) > 0.5 {
			t.Errorf("asked for %v km, got %.1f", km, got)
		}
	}
	// It cannot be longer than the fault.
	if line, _ := s.Rupture(0, 1.5, 5000, 100); math.Abs(lengthKm(line)-333.6) > 1 {
		t.Errorf("a break longer than its fault: %.0f km", lengthKm(line))
	}
}

// flat is a view that maps a degree to two columns and one row, centred
// on 0, 0, with the hemisphere facing it in front.
func flat(w, h int, others, names bool) View {
	return View{
		W: w, H: h, Others: others, Names: names,
		Centre: geo.UnitVector(0, 0), Reach: math.Pi,
		Point: func(v [3]float64) (int, int, bool) {
			lat := math.Asin(v[1]) * 180 / math.Pi
			lon := math.Atan2(v[2], v[0]) * 180 / math.Pi
			return w/2 + int(math.Round(lon*2)), h/2 - int(math.Round(lat)), v[0] > 0
		},
	}
}

// TestTraceDrawsLinesThatFollowTheFault: a north-south plate boundary is
// drawn upright in the major tone and named in capitals; a level fault
// inside a plate shows only when Others is set, in its own tone, and is
// named, without its bracketed part, only when Names is set too.
func TestTraceDrawsLinesThatFollowTheFault(t *testing.T) {
	s := FromLines(
		Line{Name: "Pacific / Nazca", Kind: Ridge, Points: [][2]float64{{-8, -10}, {8, -10}}},
		Line{Name: "Level (north)", Kind: Normal, Points: [][2]float64{{4, -6}, {4, 12}}},
	)
	if !s.faults[0].Major || s.faults[1].Major {
		t.Fatal("a plate boundary and a fault inside a plate were not told apart")
	}
	text := func(v View) (string, map[rune]uint8) {
		grid := make([][]rune, v.H)
		for y := range grid {
			grid[y] = []rune(strings.Repeat(" ", v.W))
		}
		tones := map[rune]uint8{}
		for _, m := range s.Trace(v, nil) {
			grid[m.Y][m.X] = m.Glyph
			tones[m.Glyph] = m.Tone
		}
		rows := make([]string, len(grid))
		for y := range grid {
			rows[y] = string(grid[y])
		}
		return strings.Join(rows, "\n"), tones
	}

	far, tones := text(flat(80, 24, false, false))
	if !strings.Contains(far, "│") || tones['│'] != ToneMajor {
		t.Errorf("the plate boundary is not an upright line in the major tone:\n%s", far)
	}
	if strings.Contains(far, "─") {
		t.Errorf("a fault inside a plate is drawn from far out:\n%s", far)
	}
	if !strings.Contains(far, "NAZCA / PACIFIC") {
		t.Errorf("the plate boundary is not named:\n%s", far)
	}

	near, tones := text(flat(80, 24, true, true))
	if !strings.Contains(near, "──────") || tones['─'] != ToneOther {
		t.Errorf("the other fault is not a level line in its own tone:\n%s", near)
	}
	if !strings.Contains(near, "Level") || strings.Contains(near, "(north)") {
		t.Errorf("the fault is not labelled by its plain name:\n%s", near)
	}

	// Named close in but not from the middle distance.
	if mid, _ := text(flat(80, 24, true, false)); strings.Contains(mid, "Level") {
		t.Errorf("a fault inside a plate is named before the view is close:\n%s", mid)
	}
}

// TestTraceStaysOnScreenAndOnTheNearSide: tracing the whole embedded map
// puts no mark off screen, and writes no label when no cell is free.
func TestTraceStaysOnScreenAndOnTheNearSide(t *testing.T) {
	s := load(t)
	v := flat(60, 20, true, true)
	for _, m := range s.Trace(v, nil) {
		if m.X < 0 || m.Y < 0 || m.X >= v.W || m.Y >= v.H {
			t.Fatalf("a mark at %d,%d on a %dx%d screen", m.X, m.Y, v.W, v.H)
		}
	}
	// Nothing is free: no labels, lines only.
	for _, m := range s.Trace(v, func(int, int) bool { return false }) {
		if !strings.ContainsRune("─│╱╲", m.Glyph) {
			t.Fatalf("a label (%q) was written where nothing was free", m.Glyph)
		}
	}
}

// TestLoadRejectsRubbish: no data, a bare magic and a wrong magic are
// all refused.
func TestLoadRejectsRubbish(t *testing.T) {
	for _, bad := range [][]byte{nil, []byte("GFL1"), []byte("NOPE00000000")} {
		if _, err := Load(bad); err == nil {
			t.Errorf("Load(%q) succeeded", bad)
		}
	}
}

// TestWithin: Within hands over the faults a rectangle may hold, as runs
// of places with the middle point, and a line over the date line comes
// as two runs, not one across the whole world.
func TestWithin(t *testing.T) {
	s := FromLines(
		Line{Name: "Here", Kind: Normal, Points: [][2]float64{{10, 20}, {11, 21}, {12, 22}}},
		Line{Name: "Far", Kind: Normal, Points: [][2]float64{{-40, -70}, {-41, -71}}},
		Line{Name: "Over", Kind: Normal, Points: [][2]float64{{0, 179}, {0, 179.9}, {0, -179.9}, {0, -179}}},
	)
	var names []string
	s.Within(9, 13, 19, 23, func(f *Fault, runs [][][]float64, mid [2]float64) {
		names = append(names, f.Name)
		if len(runs) != 1 || len(runs[0]) != 3 || math.Abs(runs[0][0][0]-20) > 1e-6 || math.Abs(runs[0][0][1]-10) > 1e-6 {
			t.Errorf("runs %v", runs)
		}
		if math.Abs(mid[0]-21) > 1e-6 || math.Abs(mid[1]-11) > 1e-6 {
			t.Errorf("middle %v", mid)
		}
	})
	if len(names) != 1 || names[0] != "Here" {
		t.Errorf("found %v", names)
	}
	s.Within(-1, 1, 178, 180, func(f *Fault, runs [][][]float64, _ [2]float64) {
		if f.Name == "Over" && (len(runs) != 2 || len(runs[0]) != 2 || len(runs[1]) != 2) {
			t.Errorf("a line over the date line came as %v", runs)
		}
	})
}
