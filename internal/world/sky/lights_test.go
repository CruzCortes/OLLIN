// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Night Lights Grid: tests
//
// The embedded grid against known lit and dark places, the pyramid from
// far away, the identity of a cell, corrupt files, and what the detail
// grid adds.

package sky

import (
	"testing"

	"github.com/CruzCortes/OLLIN/res"
)

// loadLights loads the embedded base grid, without the detail grid.
func loadLights(t *testing.T) *Lights {
	t.Helper()
	l, err := LoadLights(res.Lights)
	if err != nil {
		t.Fatalf("LoadLights: %v", err)
	}
	return l
}

// TestLightsKnownPlaces checks the embedded grid against the real world:
// cities are lit, deserts, oceans and ice are not. If the grid were flipped
// or shifted by the build, these would trade places.
func TestLightsKnownPlaces(t *testing.T) {
	l := loadLights(t)

	lit := map[string][2]float64{
		"Paris":       {48.86, 2.35},
		"Mexico City": {19.43, -99.13},
		"Tokyo":       {35.68, 139.69},
		"Cairo":       {30.04, 31.24},
		"Sao Paulo":   {-23.55, -46.63},
	}
	for name, p := range lit {
		if b, _ := l.Sample(p[0], p[1], 0.25); b < 0.5 {
			t.Errorf("%s: brightness %.2f, want a bright city", name, b)
		}
	}

	dark := map[string][2]float64{
		"Sahara":      {23, 10},
		"mid-Pacific": {0, -140},
		"Greenland":   {72, -40},
		"Antarctica":  {-80, 0},
	}
	for name, p := range dark {
		if b, _ := l.Sample(p[0], p[1], 0.25); b != 0 {
			t.Errorf("%s: brightness %.2f, want dark", name, b)
		}
	}
}

// TestLightsZoomedOut checks the pyramid: from far away one screen cell
// covers degrees of ground, and a lit region must still read as lit while
// an empty one stays empty.
func TestLightsZoomedOut(t *testing.T) {
	l := loadLights(t)
	if len(l.levels) < 4 {
		t.Fatalf("pyramid has %d levels, want at least 4", len(l.levels))
	}
	if b, _ := l.Sample(51, 5, 4); b < lightFloor { // Benelux / Ruhr
		t.Errorf("north-west Europe at 4°/cell: brightness %.3f, want visible", b)
	}
	// Open ocean and ice cap: nothing for degrees around. (Deserts are not
	// a fair test here — a lone oasis town or gas flare inside a 4-degree
	// cell is meant to survive as a faint dot.)
	if b, _ := l.Sample(0, -140, 4); b != 0 {
		t.Errorf("mid-Pacific at 4°/cell: brightness %.3f, want dark", b)
	}
	if b, _ := l.Sample(74, -40, 4); b != 0 {
		t.Errorf("Greenland ice at 4°/cell: brightness %.3f, want dark", b)
	}
}

// TestLightsCellIdentity checks the sparkle's anchor: nearby samples inside
// one grid cell share an identity, different places do not, and a sample
// on the antimeridian is read from the finest level without a panic.
func TestLightsCellIdentity(t *testing.T) {
	l := loadLights(t)
	_, a := l.Sample(48.86, 2.35, 0.25)
	_, b := l.Sample(48.87, 2.36, 0.25)
	_, c := l.Sample(19.43, -99.13, 0.25)
	if a != b {
		t.Error("two points in one grid cell got different identities")
	}
	if a == c {
		t.Error("Paris and Mexico City share an identity")
	}
	// The antimeridian wraps instead of running off the grid.
	if _, east := l.Sample(0, 180, 0.25); east>>28 != 0 {
		t.Errorf("unexpected level in identity %x", east)
	}
}

// TestLoadLightsRejectsGarbage: a corrupt file is an error, never a panic.
func TestLoadLightsRejectsGarbage(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("nope"), []byte("GLT1\x02\x00\x02\x00junk")} {
		if _, err := LoadLights(data); err == nil {
			t.Errorf("LoadLights(%q) succeeded, want an error", data)
		}
	}
}

// TestDetailExtendsThePyramid: the detail grid adds finer levels below the
// base grid and leaves every level that was already there untouched, so
// the world looks the same from far away with or without it.
func TestDetailExtendsThePyramid(t *testing.T) {
	plain, err := LoadLights(res.Lights)
	if err != nil {
		t.Fatal(err)
	}
	detailed, err := LoadLights(res.Lights)
	if err != nil {
		t.Fatal(err)
	}
	if err := detailed.AddDetail(res.LightsDetail); err != nil {
		t.Fatal(err)
	}

	if got, want := len(detailed.levels), len(plain.levels)+2; got != want {
		t.Fatalf("pyramid has %d levels with detail, want %d (two finer ones)", got, want)
	}
	if detailed.baseDeg != 0.0625 {
		t.Errorf("finest level is %.4f degrees per cell, want 0.0625", detailed.baseDeg)
	}

	// From far away (a quarter degree per screen cell and up) nothing changes.
	for _, deg := range []float64{0.25, 0.5, 1, 3} {
		for _, place := range [][2]float64{{48.86, 2.35}, {40.71, -74.0}, {35.68, 139.69}, {0, -30}} {
			a, _ := plain.Sample(place[0], place[1], deg)
			b, _ := detailed.Sample(place[0], place[1], deg)
			if a != b {
				t.Errorf("at %.2f deg/cell, %v reads %.3f without detail and %.3f with", deg, place, a, b)
			}
		}
	}
}

// TestDetailResolvesACity: up close the coarse grid gives one value for a
// whole 28 km block; the detail grid tells places inside it apart. Walk
// east across greater Paris one detail cell (a sixteenth of a degree) at
// a time and count the distinct readings.
func TestDetailResolvesACity(t *testing.T) {
	plain, _ := LoadLights(res.Lights)
	detailed, _ := LoadLights(res.Lights)
	if err := detailed.AddDetail(res.LightsDetail); err != nil {
		t.Fatal(err)
	}

	distinct := func(l *Lights) int {
		seen := map[float64]bool{}
		for i := 0; i < 16; i++ {
			v, _ := l.Sample(48.86, 1.85+float64(i)*0.0625, 0.0625)
			seen[v] = true
		}
		return len(seen)
	}
	coarse, fine := distinct(plain), distinct(detailed)
	if coarse > 5 {
		t.Fatalf("coarse grid gave %d distinct readings over 1 degree; the walk crosses at most 5 of its cells", coarse)
	}
	if fine < 2*coarse {
		t.Errorf("detail grid gave %d distinct readings across Paris, the coarse grid %d: no extra detail", fine, coarse)
	}
}

// TestDetailMustLineUp: a grid that is not the base grid doubled is
// refused and the pyramid is left as it was.
func TestDetailMustLineUp(t *testing.T) {
	l, _ := LoadLights(res.Lights)
	before := len(l.levels)
	if err := l.AddDetail(res.Lights); err == nil { // same size as the base
		t.Error("a detail grid no finer than the base was accepted")
	}
	if err := l.AddDetail([]byte("junk")); err == nil {
		t.Error("a corrupt detail grid was accepted")
	}
	if len(l.levels) != before {
		t.Errorf("a refused detail grid changed the pyramid: %d levels, was %d", len(l.levels), before)
	}
}
