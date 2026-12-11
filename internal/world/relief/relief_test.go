// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Elevation Layer: tests
//
// The height codes, the shipped grid against places whose height is well
// known, the coarser levels, and what Lay draws over and leaves alone.

package relief

import (
	"math"
	"testing"

	"github.com/CruzCortes/OLLIN/res"
)

// TestCodesKeepTheHeight: no height codes as 0, a higher one never has a
// lower code, and a code reads back within a step of what went in (top,
// for anything above it).
func TestCodesKeepTheHeight(t *testing.T) {
	last := uint8(0)
	for _, h := range []float64{0, 3, 40, 200, 700, 1500, 3000, 4500, 6000, 8850, 12000} {
		c := Code(h)
		if c == 0 || c < last {
			t.Fatalf("Code(%v) = %d after %d: land is never 0, and higher is never a lower code", h, c, last)
		}
		last = c
		want := math.Min(h, top)
		// A step is a few metres on low ground, about seventy at the top.
		if got := Metres(c); math.Abs(got-want) > 5+want*0.012 {
			t.Errorf("%v m is stored as %d, which reads back as %.0f m", h, c, got)
		}
	}
}

// TestTheRealMap: the shipped grid is sea and land of the right height at
// known places, stays so read from far out, takes the poles and the date
// line without falling off the grid, names its bands, and a corrupt file
// does not load.
func TestTheRealMap(t *testing.T) {
	m, err := Load(res.Elevation)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name     string
		lat, lon float64
		lo, hi   float64 // metres; lo < 0 = must be sea
	}{
		{"mid Pacific", 0, -150, -1, -1},
		{"North Atlantic", 40, -40, -1, -1},
		{"Amazon basin", -3.5, -62, 0, 200},
		{"Netherlands", 52.3, 5.3, 0, 60},
		{"Denver", 39.74, -104.99, 1400, 2300},
		{"Tibetan plateau", 33, 88, 4500, 5600},
		{"Altiplano", -17.5, -68, 3500, 4600},
		{"Greenland ice", 72, -40, 2500, 3400},
		{"South Pole", -89.5, 0, 2400, 3200},
	} {
		h, land := m.At(c.lat, c.lon, 0.25)
		switch {
		case c.lo < 0 && land:
			t.Errorf("%s is land at %.0f m, want sea", c.name, h)
		case c.lo >= 0 && (!land || h < c.lo || h > c.hi):
			t.Errorf("%s: %.0f m (land %v), want %v to %v", c.name, h, land, c.lo, c.hi)
		}
	}

	// From far out a cell is the average of what is under it: Tibet is
	// still high and the ocean still sea.
	if h, land := m.At(33, 88, 4); !land || h < 3500 {
		t.Errorf("Tibet from far out: %.0f m (land %v)", h, land)
	}
	if _, land := m.At(0, -150, 4); land {
		t.Error("the Pacific from far out is land")
	}
	if len(m.levels) < 4 {
		t.Errorf("%d levels, want the pyramid down to about 4 degrees", len(m.levels))
	}
	// The date line and the poles do not fall off the grid.
	for _, p := range [][2]float64{{90, 0}, {-90, 0}, {10, 180}, {10, -180}, {10, 540}} {
		m.At(p[0], p[1], 0.25)
	}

	if Describe(50) != "lowland" || Describe(2000) != "mountains" || Describe(8000) != "the highest ground" {
		t.Error("the bands are misnamed")
	}
	if _, err := Load([]byte("nope")); err == nil {
		t.Error("a corrupt file loads")
	}
}

// TestLay: blank cells and grid dots over land take the band's mark and
// tone, the sea, borders and rim are left alone, and the layer's marks,
// tones and colours agree with one another.
func TestLay(t *testing.T) {
	// A map of four columns: sea, lowland, mountains, the highest.
	codes := []uint8{0, Code(50), Code(2000), Code(6000)}
	m := FromCodes(4, 1, codes)
	grid := [][]rune{
		[]rune("    "), // blank: filled where it is land
		[]rune("····"), // the globe's grid: replaced over land, kept at sea
		[]rune("▪▪▪▪"), // borders stay
		[]rune("••••"), // the rim stays
	}
	at := func(x, y int) (lat, lon float64, edge, ok bool) {
		return 0, -180 + 90*float64(x) + 45, y == 3, true
	}
	tones := m.Lay(grid, at, 90)

	if got := string(grid[0]); got != " ,^^" && got != " ,^▲" {
		t.Errorf("blank row became %q", got)
	}
	if grid[1][0] != '·' || grid[1][1] != ',' {
		t.Errorf("grid-dot row became %q: dots stay at sea and give way on land", string(grid[1]))
	}
	if string(grid[2]) != "▪▪▪▪" || string(grid[3]) != "••••" {
		t.Errorf("borders or rim were drawn over: %q %q", string(grid[2]), string(grid[3]))
	}
	if want := []uint8{0, ToneLow, ToneMountains, ToneHighest}; string(tones[0]) != string(want) {
		t.Errorf("tones %v, want %v", tones[0], want)
	}
	for _, r := range tones[2] {
		if r != 0 {
			t.Error("a tone where the layer drew nothing")
		}
	}

	// Its marks are its own: never a city light's or the globe's.
	for _, r := range ".:*▪·• " {
		if IsMark(r) {
			t.Errorf("%q is taken for a mark of this layer", r)
		}
	}
	for _, b := range bands {
		if !IsMark(b.Glyph) {
			t.Errorf("%q is drawn but not recognised", b.Glyph)
		}
	}
	if len(Palette()) != int(ToneHighest) {
		t.Errorf("%d colours for %d tones", len(Palette()), ToneHighest)
	}
}
