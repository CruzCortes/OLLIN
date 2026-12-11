// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Ocean: tests
//
// The wave speed, land told from sea in the embedded grid, arrival times
// against six recorded ocean crossings, waves going round land, the
// distance limit, and the roundness of a front over a flat sea.

package ocean

import (
	"math"
	"testing"

	"github.com/CruzCortes/OLLIN/res"
)

// load decodes the embedded depth grid, failing the test if it cannot.
func load(t testing.TB) *Sea {
	t.Helper()
	s, err := Load(res.Depth)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// wetWithin lists the sea cells within a distance of a place.
func wetWithin(s *Sea, lat, lon, km float64) []int32 {
	var cells []int32
	s.Within(lat, lon, km, func(i int32, _ float64) {
		if s.Wet(i) {
			cells = append(cells, i)
		}
	})
	return cells
}

// harbour is the sea cell nearest a port, looked for within 150 km.
func harbour(t *testing.T, s *Sea, lat, lon float64) int32 {
	t.Helper()
	best, bestKm := int32(-1), math.Inf(1)
	s.Within(lat, lon, 150, func(i int32, km float64) {
		if s.Wet(i) && km < bestKm {
			best, bestKm = i, km
		}
	})
	if best < 0 {
		t.Fatalf("no sea within 150 km of %.2f, %.2f", lat, lon)
	}
	return best
}

// TestSpeedIsRootGDepth: 713 km/h over 4,000 m and 159 km/h over 200 m.
func TestSpeedIsRootGDepth(t *testing.T) {
	// 198 m/s over 4,000 m: the textbook figure.
	if got := SpeedKmh(4000); math.Abs(got-713) > 1 {
		t.Errorf("speed over 4000 m = %.1f km/h, want 713", got)
	}
	if got := SpeedKmh(200); math.Abs(got-159) > 1 {
		t.Errorf("speed over 200 m = %.1f km/h, want 159", got)
	}
}

// TestKnowsLandFromSea: open ocean is sea; continents and the two ice
// sheets are land; the Mariana Trench cell is at least 6,000 m deep.
func TestKnowsLandFromSea(t *testing.T) {
	s := load(t)
	for _, c := range []struct {
		name     string
		lat, lon float64
		wet      bool
	}{
		{"mid Pacific", 0, -150, true},
		{"mid Atlantic", 30, -40, true},
		{"Kansas", 38.5, -98, false},
		{"Sahara", 23, 10, false},
		{"Tibet", 32, 88, false},
		{"Antarctic ice sheet", -80, 60, false}, // below sea level only under the ice
		{"Greenland ice sheet", 72, -40, false},
	} {
		if got := s.Wet(s.Index(c.lat, c.lon)); got != c.wet {
			t.Errorf("%s: sea = %v, want %v", c.name, got, c.wet)
		}
	}
	if d := s.Depth(s.Index(11.3, 142.2)); d < 6000 {
		t.Errorf("Mariana Trench cell is %.0f m deep, want a trench", d)
	}
}

// TestArrivalsMatchHistory: the arrival times tide gauges recorded for
// six ocean crossings, with each wave started from every sea cell within
// half the rupture length of the epicentre. NOAA's own travel-time maps
// are good to about half an hour; a grid this coarse is held to 6%.
func TestArrivalsMatchHistory(t *testing.T) {
	s := load(t)
	hilo := [2]float64{19.73, -155.06}
	crescentCity := [2]float64{41.74, -124.18}
	for _, c := range []struct {
		name          string
		lat, lon      float64
		halfRuptureKm float64
		to            [2]float64
		hours         float64
	}{
		{"1960 Chile to Hilo", -38.24, -73.05, 450, hilo, 14.8},
		{"1960 Chile to Japan", -38.24, -73.05, 450, [2]float64{39.64, 141.97}, 22},
		{"1946 Aleutian to Hilo", 53.49, -162.83, 60, hilo, 4.9},
		{"1964 Alaska to Hilo", 60.91, -147.34, 400, hilo, 5.4},
		{"1964 Alaska to Crescent City", 60.91, -147.34, 400, crescentCity, 4.1},
		{"2011 Tohoku to Crescent City", 38.30, 142.37, 250, crescentCity, 9.8},
	} {
		f := s.Travel(wetWithin(s, c.lat, c.lon, c.halfRuptureKm), 0)
		got := float64(f.Hours[harbour(t, s, c.to[0], c.to[1])])
		if off := math.Abs(got-c.hours) / c.hours; off > 0.06 {
			t.Errorf("%s: %.2f h, observed %.1f h (%.0f%% off)", c.name, got, c.hours, off*100)
		}
	}
}

// TestWavesGoRoundLand: the Pacific cannot be reached from the Caribbean
// across Panama, only the long way round (15 hours and 10,000 km or
// more), and a wave never arrives on land.
func TestWavesGoRoundLand(t *testing.T) {
	s := load(t)
	caribbean := wetWithin(s, 12, -78, 80)
	f := s.Travel(caribbean, 0)

	pacificSide := harbour(t, s, 7, -80.5) // about 600 km away as the crow flies
	if h := f.Hours[pacificSide]; h < 15 {
		t.Errorf("Caribbean to the Pacific side of Panama in %.1f h: the wave crossed the isthmus", h)
	}
	if f.Hours[s.Index(38.5, -98)] != Never {
		t.Error("the wave arrived in Kansas")
	}
	if km := f.Km[pacificSide]; km < 10000 {
		t.Errorf("path to the Pacific side = %.0f km, want the way round South America", km)
	}
}

// TestTravelStopsAtItsLimit: with a 1,000 km limit a cell 550 km off is
// reached and one 2,200 km off is not; with no source nothing is reached.
func TestTravelStopsAtItsLimit(t *testing.T) {
	s := load(t)
	f := s.Travel(wetWithin(s, 0, -150, 60), 1000)
	if f.Hours[s.Index(0, -145)] == Never {
		t.Error("a cell 550 km away was not reached within a 1000 km limit")
	}
	if f.Hours[s.Index(0, -130)] != Never {
		t.Error("a cell 2200 km away was reached despite a 1000 km limit")
	}
	if got := s.Travel(nil, 0); got.Hours[s.Index(0, -150)] != Never {
		t.Error("a wave with no source arrived somewhere")
	}
}

// TestFrontIsRoundOnAFlatSea: over water of one depth the wave front must
// be a circle, whichever way it heads: never early, at most 3.5% late.
// And At, read 0.1° apart, gives a small step outward.
func TestFrontIsRoundOnAFlatSea(t *testing.T) {
	const w, h = 720, 360
	depth := make([]uint16, w*h)
	for i := range depth {
		depth[i] = 4000
	}
	s := FromDepths(w, h, depth)
	src := s.Index(0, 0)
	f := s.Travel([]int32{src}, 0)

	for _, bearing := range []float64{0, 22.5, 45, 67.5, 90, 135, 200, 290} {
		rad := bearing * math.Pi / 180
		lat, lon := 20*math.Cos(rad), 20*math.Sin(rad)
		i := s.Index(lat, lon)
		cLat, cLon := s.Centre(i)
		sLat, sLon := s.Centre(src)
		want := ArcKm(sLat, sLon, cLat, cLon) / SpeedKmh(4000)
		if got := float64(f.Hours[i]); got < want*0.999 || got > want*1.035 {
			t.Errorf("bearing %.1f°: %.3f h, straight-line %.3f h (%.1f%% late)", bearing, got, want, (got/want-1)*100)
		}
	}

	// And read between cells it changes smoothly.
	a, _, okA := f.At(s, 10.1, 10.1)
	b, _, okB := f.At(s, 10.2, 10.1)
	if !okA || !okB || b <= a || b-a > 0.05 {
		t.Errorf("arrival 0.1° apart: %.4f h then %.4f h; want a small step outward", a, b)
	}
}

// TestLoadRejectsRubbish: no data, a bare magic and a wrong magic are
// all refused.
func TestLoadRejectsRubbish(t *testing.T) {
	for _, bad := range [][]byte{nil, []byte("GDP1"), []byte("NOPE00000000")} {
		if _, err := Load(bad); err == nil {
			t.Errorf("Load(%q) succeeded", bad)
		}
	}
}
