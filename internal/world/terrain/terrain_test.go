// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Terrain: tests
//
// A terrain written to a file and read back, a tile cut into pieces and
// its coarser grids, and the shipped ground: known heights, the date
// line and Colorado's peaks.

package terrain

import (
	"math"
	"testing"

	"github.com/CruzCortes/OLLIN/res"
)

// TestRoundTripAndHeight: a terrain written to a file and read back is
// the same ground, Height blends between cells, knows water and knows
// where it has none, and a file that is not terrain does not load.
func TestRoundTripAndHeight(t *testing.T) {
	// 4x4 cells, a degree each: a slope rising east, its north-west cell sea.
	cells := []int16{
		Sea, 100, 200, 300,
		0, 100, 200, 300,
		0, 100, 200, 300,
		0, 100, 200, 300,
	}
	file, err := Encode(New(Tile{North: 10, West: 20, PerDegree: 1, W: 4, H: 4, Metres: cells}))
	if err != nil {
		t.Fatal(err)
	}
	tr, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := tr.Tiles()[0].Cells(); len(got) != 16 || got[0] != Sea || got[7] != 300 || got[12] != 0 {
		t.Fatalf("read back as %v", got)
	}
	// Half way between the 100 and 200 columns.
	if m, water, ok := tr.Height(8, 22, 0); !ok || water || math.Abs(m-150) > 0.01 {
		t.Errorf("between two cells: %v m, water %v, ok %v; want 150", m, water, ok)
	}
	if _, water, ok := tr.Height(9.6, 20.4, 0); !ok || !water {
		t.Errorf("the sea cell: water %v, ok %v", water, ok)
	}
	if _, _, ok := tr.Height(50, 22, 0); ok {
		t.Error("ground was found outside the tile")
	}
	if tr.Covers(50, 22) || !tr.Covers(8, 22) {
		t.Error("Covers disagrees with the tile")
	}
	// Coarsely, the same slope is still a slope and still in range.
	if m, _, ok := tr.Height(8, 22, 500); !ok || m < 0 || m > 300 {
		t.Errorf("at a coarse grain: %v m, ok %v", m, ok)
	}
	if _, err := Load([]byte("nope")); err == nil {
		t.Error("a file that is not terrain was read")
	}
}

// TestPieces: a tile bigger than one piece reads back cell for cell, a
// piece of nothing but sea is not stored, and at each coarser level five
// cells, some on the seams, match what coarsening the whole grid gives.
func TestPieces(t *testing.T) {
	const w, h = 1100, 600
	cells := make([]int16, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			cells[y*w+x] = Sea
			if x >= pieceSide { // the first column of pieces is sea
				cells[y*w+x] = int16((x*7 + y*3) % 900)
			}
		}
	}
	file, err := Encode(New(Tile{North: 60, West: 0, PerDegree: 10, W: w, H: h, Metres: cells}))
	if err != nil {
		t.Fatal(err)
	}
	tr, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	tile := &tr.Tiles()[0]
	if len(tile.pieces) != 6 || tile.pieces[0].packed != nil || tile.pieces[1].packed == nil {
		t.Fatalf("%d pieces; the sea one stored: %v", len(tile.pieces), tile.pieces[0].packed != nil)
	}
	got := tile.Cells()
	for i := range cells {
		if got[i] != cells[i] {
			t.Fatalf("cell %d read back as %d, not %d", i, got[i], cells[i])
		}
	}
	// Coarser, a cell is what coarsening the whole grid would make it.
	whole, gw, gh := cells, w, h
	for level := 1; level <= tile.depth; level++ {
		whole = coarsen(whole, gw, gh)
		gw, gh = (gw+1)/2, (gh+1)/2
		for _, at := range [][2]int{{0, 0}, {gw - 1, gh - 1}, {gw / 2, gh / 2}, {pieceSide >> level, 3}, {pieceSide>>level - 1, gh - 1}} {
			if got, want := tile.cell(level, at[0], at[1]), whole[at[1]*gw+at[0]]; got != want {
				t.Errorf("level %d cell %v is %d, not %d", level, at, got, want)
			}
		}
	}
}

// TestShippedGround: in the ground OLLIN ships Denver stands about a mile
// high, the Pacific is water, the rest of the world is there, the date
// line is no edge, and Colorado's five highest peaks come back in order,
// none on top of the highest.
func TestShippedGround(t *testing.T) {
	tr, err := Load(res.Terrain)
	if err != nil {
		t.Fatal(err)
	}
	if m, water, ok := tr.Height(39.74, -104.99, 0); !ok || water || m < 1500 || m > 1750 {
		t.Errorf("Denver: %v m, water %v, ok %v", m, water, ok)
	}
	if _, water, ok := tr.Height(36, -124.5, 0); !ok || !water {
		t.Errorf("the Pacific off California: water %v, ok %v", water, ok)
	}
	// The rest of the world, at half the detail.
	if m, water, ok := tr.Height(48.85, 2.35, 0); !ok || water || m < 20 || m > 200 {
		t.Errorf("Paris: %v m, water %v, ok %v", m, water, ok)
	}
	if m, _, ok := tr.Height(27.99, 86.93, 0); !ok || m < 6000 {
		t.Errorf("Everest: %v m, ok %v", m, ok)
	}
	if m, water, ok := tr.Height(-77.5, 162, 0); !ok || water || m < 100 {
		t.Errorf("Antarctica: %v m, water %v, ok %v", m, water, ok)
	}
	if _, water, ok := tr.Height(0, -30, 0); !ok || !water {
		t.Errorf("the mid-Atlantic: water %v, ok %v", water, ok)
	}
	// The world has no edge at the date line: the ground east of it is
	// the ground west of it, and a longitude past 180 is still a place.
	west, _, _ := tr.Height(66.5, 179.999, 0)
	east, _, ok := tr.Height(66.5, -179.999, 0)
	past, _, _ := tr.Height(66.5, 180.001, 0)
	if !ok || west < 50 || math.Abs(west-east) > 15 || math.Abs(past-east) > 1 {
		t.Errorf("across the date line in Chukotka: %v m, %v m, %v m", west, east, past)
	}
	if !tr.Covers(61.2, -149.9) || !tr.Covers(21.3, -157.8) {
		t.Error("no ground for Anchorage or Honolulu")
	}
	peaks := tr.Peaks(37, 41, -109, -102, 5)
	if len(peaks) != 5 || peaks[0].Metres < 3800 || peaks[0].Metres > 4401 {
		t.Fatalf("Colorado's peaks: %+v", peaks)
	}
	for i := 1; i < len(peaks); i++ {
		if peaks[i].Metres > peaks[i-1].Metres {
			t.Errorf("peaks out of order: %+v", peaks)
		}
		if math.Hypot(peaks[i].Lon-peaks[0].Lon, peaks[i].Lat-peaks[0].Lat) < 0.5 {
			t.Errorf("two peaks on top of each other: %+v", peaks)
		}
	}
}
