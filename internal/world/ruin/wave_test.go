// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Wave: tests
//
// Tsunamis over the embedded depth grid: which earthquakes raise one and
// how far it is followed, arrival times and heights against observed
// ones, the harm to a coast, the drawing of the front, and a bomb's wave.

package ruin

import (
	"math"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/world/ocean"
	"github.com/CruzCortes/OLLIN/res"
)

// theSea is the embedded ocean, loaded once for all the tests.
var theSea *ocean.Sea

// Shore is a stretch of coast the wave reaches.
type Shore struct {
	Lat, Lon float64
	Hours    float64 // after the earthquake
	Metres   float64
}

// Shores lists the land the wave reaches, in no particular order.
func (w *Wave) Shores() []Shore {
	var out []Shore
	for i, at := range w.floodAt {
		if at == ocean.Never || w.sea.Wet(int32(i)) {
			continue
		}
		lat, lon := w.sea.Centre(int32(i))
		out = append(out, Shore{lat, lon, float64(at), float64(w.floodH[i])})
	}
	return out
}

// withSea makes an untouched world that has the embedded ocean.
func withSea(t *testing.T) *State {
	t.Helper()
	if theSea == nil {
		sea, err := ocean.Load(res.Depth)
		if err != nil {
			t.Fatal(err)
		}
		theSea = sea
	}
	return New().SetSea(theSea)
}

// shoreNear is the reached shore closest to a place, within 100 km.
func shoreNear(w *Wave, lat, lon float64) (Shore, bool) {
	best, bestKm := Shore{}, 100.0
	for _, s := range w.Shores() {
		if km := ocean.ArcKm(lat, lon, s.Lat, s.Lon); km < bestKm {
			best, bestKm = s, km
		}
	}
	return best, bestKm < 100
}

// TestWhichEarthquakesRaiseAWave: none below M7.1, inland or without a
// sea, each with its reason; otherwise one followed for 300 km, 1,000 km
// or the whole ocean by magnitude, from a coast as well as from the sea.
func TestWhichEarthquakesRaiseAWave(t *testing.T) {
	start := time.Unix(1_700_000_000, 0)
	offJapan := [2]float64{38.3, 142.37}
	for _, c := range []struct {
		name      string
		lat, lon  float64
		magnitude float64
		why       string  // why not; "" = a wave
		reach     float64 // km; 0 = the ocean
	}{
		{"M7.0 at sea", offJapan[0], offJapan[1], 7.0, NoWaveTooSmall, 0},
		{"M9 in Kansas", 38.5, -98, 9, NoWaveInland, 0},
		{"M7.2 at sea", offJapan[0], offJapan[1], 7.2, "", 300},
		{"M7.7 at sea", offJapan[0], offJapan[1], 7.7, "", 1000},
		{"M8.5 at sea", offJapan[0], offJapan[1], 8.5, "", 0},
		{"M8 on the coast", 35.6, 139.8, 8, "", 0}, // Tokyo: on land, by the sea
	} {
		q := withSea(t).AddQuake(c.lat, c.lon, c.magnitude, start)
		switch {
		case c.why != "" && (q.Wave != nil || q.NoWave != c.why):
			t.Errorf("%s: wave %v, reason %q; want none because %q", c.name, q.Wave != nil, q.NoWave, c.why)
		case c.why == "" && q.Wave == nil:
			t.Errorf("%s: no wave (%s)", c.name, q.NoWave)
		case c.why == "" && q.Wave.ReachKm != c.reach:
			t.Errorf("%s: followed %v km, want %v", c.name, q.Wave.ReachKm, c.reach)
		}
	}
	if q := New().AddQuake(offJapan[0], offJapan[1], 9, start); q.Wave != nil || q.NoWave != NoWaveNoSea {
		t.Error("a world without a sea raised a wave")
	}
}

// TestRuptureGrowsWithMagnitude: the break is about 100 km at M7.5 and
// about 500 km at M9.
func TestRuptureGrowsWithMagnitude(t *testing.T) {
	// Goda et al. 2016: about 100 km at M7.5, 500 km at M9.
	if km := RuptureKm(7.5); km < 80 || km > 130 {
		t.Errorf("M7.5 rupture = %.0f km", km)
	}
	if km := RuptureKm(9); km < 400 || km > 600 {
		t.Errorf("M9 rupture = %.0f km", km)
	}
}

// TestAlaskaReachesCalifornia: the 1964 earthquake (M9.2) reached
// Crescent City in 4.1 hours and Hilo in 5.4, and did damage in both. The
// wave must arrive within 0.6 h of that, about 1 to 6 m high.
func TestAlaskaReachesCalifornia(t *testing.T) {
	q := withSea(t).AddQuake(60.91, -147.34, 9.2, time.Unix(1_700_000_000, 0))
	if q.Wave == nil {
		t.Fatal("no wave")
	}
	for _, c := range []struct {
		name     string
		lat, lon float64
		hours    float64
	}{{"Crescent City", 41.74, -124.18, 4.1}, {"Hilo", 19.73, -155.06, 5.4}} {
		s, ok := shoreNear(q.Wave, c.lat, c.lon)
		if !ok {
			t.Errorf("%s was not reached", c.name)
			continue
		}
		if math.Abs(s.Hours-c.hours) > 0.6 {
			t.Errorf("%s reached after %.1f h, observed %.1f", c.name, s.Hours, c.hours)
		}
		if s.Metres < DamageMetres*0.9 || s.Metres > 6 {
			t.Errorf("%s: %.1f m, want a damaging wave of a few metres", c.name, s.Metres)
		}
	}
}

// TestWaveFadesWithDistance: an M9.1 off Japan is near its greatest
// height at Sendai, under a fifth of that at Hawaii, and reaches Hawaii
// in 6.5 to 8.5 hours (observed: about 7.6).
func TestWaveFadesWithDistance(t *testing.T) {
	q := withSea(t).AddQuake(38.3, 142.37, 9.1, time.Unix(1_700_000_000, 0))
	sendai, ok1 := shoreNear(q.Wave, 38.3, 141.0)
	hawaii, ok2 := shoreNear(q.Wave, 19.73, -155.06)
	if !ok1 || !ok2 {
		t.Fatal("Sendai or Hawaii not reached")
	}
	if sendai.Metres < 8 || sendai.Metres > q.Wave.Highest+0.01 {
		t.Errorf("Sendai: %.1f m, want near the most (%.1f m)", sendai.Metres, q.Wave.Highest)
	}
	if hawaii.Metres >= sendai.Metres/5 {
		t.Errorf("Hawaii %.1f m against Sendai %.1f m: the wave did not fade", hawaii.Metres, sendai.Metres)
	}
	if hawaii.Hours < 6.5 || hawaii.Hours > 8.5 {
		t.Errorf("Hawaii reached after %.1f h, observed about 7.6", hawaii.Hours)
	}
}

// TestCoastIsHurtOnlyOnceTheWaveArrives: a shore is unharmed half an hour
// before the wave; after it the lights are out and a small share of the
// people are lost, and the flooded coast does not count as burnt.
func TestCoastIsHurtOnlyOnceTheWaveArrives(t *testing.T) {
	st := withSea(t)
	start := time.Unix(1_700_000_000, 0)
	q := st.AddQuake(60.91, -147.34, 9.2, start)
	shore, ok := shoreNear(q.Wave, 41.74, -124.18)
	if !ok {
		t.Fatal("Crescent City not reached")
	}
	at := func(hours float64) time.Time {
		return start.Add(time.Duration(hours / WaveHoursPerSecond * float64(time.Second)))
	}

	if out, dead := st.Harm(at(shore.Hours-0.5))(shore.Lat, shore.Lon); out != 0 || dead != 0 {
		t.Errorf("half an hour before the wave: out %.2f, dead %.4f", out, dead)
	}
	out, dead := st.Harm(at(shore.Hours+0.1))(shore.Lat, shore.Lon)
	if out <= 0 || dead <= 0 || dead > 0.01 {
		t.Errorf("after the wave: out %.2f, dead %.5f; want lights out and a small share lost", out, dead)
	}
	// The sea floods a coast; it does not scorch it.
	if burn := st.Burn(at(shore.Hours + 0.1)); burn != nil {
		if out, _ := burn(shore.Lat, shore.Lon); out != 0 {
			t.Error("the flooded coast is drawn burnt")
		}
	}
}

// TestWaveKeepsTheWorldBusyUntilItIsSpent: while a wave crosses, the
// world is busy and its stamp keeps changing; once spent both stop, the
// world still counts as touched, and Reset clears the wave.
func TestWaveKeepsTheWorldBusyUntilItIsSpent(t *testing.T) {
	st := withSea(t)
	start := time.Unix(1_700_000_000, 0)
	q := st.AddQuake(38.3, 142.37, 9.1, start)

	mid := start.Add(8 * time.Second) // eight hours out
	if !st.Busy(mid) || !st.Washing(mid) || st.Wash(mid, 100) == nil {
		t.Error("the world is at rest with a wave in mid-ocean")
	}
	if st.Stamp(mid) == st.Stamp(mid.Add(time.Second)) {
		t.Error("the picture is not redrawn as the wave reaches new coasts")
	}
	end := start.Add(2 * time.Minute)
	if !q.Wave.Over(end) || st.Busy(end) || st.Wash(end, 100) != nil {
		t.Error("the wave never ends")
	}
	if st.Stamp(end) != st.Stamp(end.Add(time.Second)) {
		t.Error("the picture keeps being redrawn after the wave is spent")
	}
	if !st.Touched() {
		t.Error("a world a wave has crossed counts as untouched")
	}

	st.Reset()
	if len(st.Waves()) != 0 || st.Touched() || st.Washing(mid) {
		t.Error("reset left a wave behind")
	}
}

// TestTheFrontIsWhereTheWaveHasGot: four hours out the wave is drawn
// where it has passed, and neither ahead of the front nor on land.
func TestTheFrontIsWhereTheWaveHasGot(t *testing.T) {
	st := withSea(t)
	start := time.Unix(1_700_000_000, 0)
	st.AddQuake(38.3, 142.37, 9.1, start)
	wash := st.Wash(start.Add(4*time.Second), 100)

	// Four hours out the front is some 2,800 km from Japan: short of
	// that it has passed (crests with calm between them), 5,000 km east
	// it is yet to come.
	crests := 0
	for lon := 150.0; lon <= 178; lon += 0.25 {
		if _, _, ok := wash(38, lon); ok {
			crests++
		}
	}
	if crests < 5 {
		t.Errorf("%d cells of wave where it has already passed", crests)
	}
	if _, _, ok := wash(38, -160); ok {
		t.Error("the wave is drawn where it has not yet arrived")
	}
	if _, _, ok := wash(38.5, -98); ok {
		t.Error("the wave is drawn in Kansas")
	}
}

// TestABombInTheSeaMakesOnlyALocalWave: a bomb off a coast raises one
// wave that reaches the shore beside it and nothing beyond twice
// splashKm; a bomb on land raises none.
func TestABombInTheSeaMakesOnlyALocalWave(t *testing.T) {
	st := withSea(t)
	start := time.Unix(1_700_000_000, 0)
	// Off Los Angeles.
	st.AddStrike(40, -100, 33.6, -118.8, 200, start, 0)
	if len(st.Waves()) != 1 {
		t.Fatalf("%d waves, want one", len(st.Waves()))
	}
	w := st.Waves()[0]
	if _, ok := shoreNear(w, 34.0, -118.5); !ok {
		t.Error("the coast beside it was not reached")
	}
	if _, ok := shoreNear(w, 19.73, -155.06); ok {
		t.Error("a bomb's wave crossed to Hawaii")
	}
	for _, s := range w.Shores() {
		if ocean.ArcKm(33.6, -118.8, s.Lat, s.Lon) > 2*splashKm {
			t.Fatalf("shore reached %.0f km away", ocean.ArcKm(33.6, -118.8, s.Lat, s.Lon))
		}
	}

	st.Reset()
	st.AddStrike(40, -100, 48.86, 2.35, 200, start, 0) // Paris
	if len(st.Waves()) != 0 {
		t.Error("a bomb on land raised a wave")
	}
}
