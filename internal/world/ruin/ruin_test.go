// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Ruin: tests
//
// Earthquakes and strikes played against a fixed clock: the scar and its
// stamp, the shaking, the missile's two acts, the sizes of strike, the
// fault an earthquake breaks, its waves, the seismogram, and what burns.

package ruin

import (
	"math"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/world/faults"
)

// t0 is the instant every test's disaster starts at.
var t0 = time.Date(2026, time.December, 21, 8, 0, 0, 0, time.UTC)

// after is the instant a number of seconds after t0 (before, if negative).
func after(seconds float64) time.Time {
	return t0.Add(time.Duration(seconds * float64(time.Second)))
}

// TestQuakeLeavesAScar: lights go out from the epicentre outward while the
// ground shakes, and stay out after it stops.
func TestQuakeLeavesAScar(t *testing.T) {
	s := New()
	if s.Outage(t0) != nil || s.Busy(t0) {
		t.Fatal("an untouched world is ruined or busy")
	}
	q := s.AddQuake(19.4, -99.1, 8, t0)

	if s.Outage(after(-1)) != nil {
		t.Error("lights are out before the earthquake has begun")
	}
	if !s.Busy(after(-1)) {
		t.Error("an earthquake that is about to start is not keeping frames coming")
	}

	early, late := s.Outage(after(0.3)), s.Outage(after(60))
	if early == nil || late == nil {
		t.Fatal("no outage during or after the earthquake")
	}
	if got := late(19.4, -99.1); got < 0.9 {
		t.Errorf("outage at the epicentre afterwards = %.2f, want nearly total", got)
	}
	// 150 km away: inside an M8's 250 km of ruin, but not reached at once.
	if a, b := early(19.4, -97.67), late(19.4, -97.67); a != 0 || b <= 0 {
		t.Errorf("150 km out: %.2f early, %.2f late; want it reached only later", a, b)
	}
	if got := late(19.4, -90); got != 0 {
		t.Errorf("outage 950 km away = %.2f, want none", got)
	}

	if s.Busy(q.end().Add(time.Second)) {
		t.Error("still busy after the earthquake is over")
	}
	if s.Scars() != 1 {
		t.Errorf("scars = %d, want 1", s.Scars())
	}
}

// TestStampFollowsTheScars: the stamp is what the picture at rest
// remembers the scars by, so it must change exactly when they do.
func TestStampFollowsTheScars(t *testing.T) {
	s := New()
	clean := s.Stamp(t0)
	s.AddQuake(0, 0, 7, t0)

	before, during1, during2 := s.Stamp(after(-1)), s.Stamp(after(0.5)), s.Stamp(after(0.7))
	rest1, rest2 := s.Stamp(after(30)), s.Stamp(after(90))
	if before == clean {
		t.Error("adding a scar did not change the stamp")
	}
	if during1 == during2 || during1 == before {
		t.Error("the stamp stood still while the scar was spreading")
	}
	if rest1 != rest2 {
		t.Error("the stamp keeps changing after the scar has settled")
	}
	if rest1 == before {
		t.Error("a settled scar has the stamp of one that has not started")
	}

	s.Reset()
	if s.Stamp(after(90)) == rest1 || s.Outage(after(90)) != nil || s.Scars() != 0 {
		t.Error("Reset left something behind")
	}
}

// TestShakeDiesAway: the screen is knocked about only while the ground
// shakes, harder for a larger earthquake, and not at all for a small one.
func TestShakeDiesAway(t *testing.T) {
	reach := func(magnitude float64) (most int, q Quake) {
		s := New()
		q = s.AddQuake(10, 20, magnitude, t0)
		for ms := 0; ms < int(q.Duration.Milliseconds()); ms += 10 {
			dx, dy := s.Shake(after(float64(ms) / 1000))
			most = max(most, max(dx, -dx), max(dy, -dy))
		}
		if dx, dy := s.Shake(q.Start.Add(q.Duration)); dx != 0 || dy != 0 {
			t.Errorf("M%.0f: still shaking (%d,%d) when the earthquake is over", magnitude, dx, dy)
		}
		if dx, dy := s.Shake(after(-0.1)); dx != 0 || dy != 0 {
			t.Errorf("M%.0f: shaking before it began", magnitude)
		}
		return most, q
	}
	small, _ := reach(4)
	mid, _ := reach(6.5)
	big, _ := reach(9)
	if small != 0 || mid == 0 || big <= mid {
		t.Errorf("hardest knock: M4 %d, M6.5 %d, M9 %d; want none, some, more", small, mid, big)
	}
}

// TestMagnitudeIsClamped: a magnitude above the most or below the least
// is brought back to the limit.
func TestMagnitudeIsClamped(t *testing.T) {
	s := New()
	if q := s.AddQuake(0, 0, 99, t0); q.Magnitude != MaxMagnitude {
		t.Errorf("magnitude = %.1f, want it clamped to %.1f", q.Magnitude, MaxMagnitude)
	}
	if q := s.AddQuake(0, 0, -3, t0); q.Magnitude != MinMagnitude {
		t.Errorf("magnitude = %.1f, want it clamped to %.1f", q.Magnitude, MinMagnitude)
	}
}

// TestStrikeFliesThenExplodes: nothing is ruined while the missile is in
// the air; the flash, the knock and the scar all begin at detonation.
func TestStrikeFliesThenExplodes(t *testing.T) {
	s := New()
	flight := FlightTime(40.4, -3.7, 48.86, 2.35) // Madrid to Paris
	if flight < 2*time.Second || flight > 4*time.Second {
		t.Fatalf("flight time = %v, want a few seconds", flight)
	}
	k := s.AddStrike(40.4, -3.7, 48.86, 2.35, 80, t0, flight)
	boom := k.Detonation()

	mid := t0.Add(flight / 2)
	if s.Outage(mid) != nil {
		t.Error("the target is ruined while the missile is still flying")
	}
	if _, ok := s.Glare(mid); ok {
		t.Error("a flash before the explosion")
	}
	if dx, dy := s.Shake(mid); dx != 0 || dy != 0 {
		t.Error("the screen shakes before the explosion")
	}
	if !s.Busy(mid) {
		t.Error("a missile in flight is not keeping frames coming")
	}

	if tone, ok := s.Glare(boom.Add(20 * time.Millisecond)); !ok || tone != ToneFlash {
		t.Error("no white flash at detonation")
	}
	if tone, ok := s.Glare(boom.Add(180 * time.Millisecond)); !ok || tone != ToneHot {
		t.Error("the flash does not fade through amber")
	}
	if _, ok := s.Glare(boom.Add(time.Second)); ok {
		t.Error("the flash never ends")
	}
	knocked := false
	for ms := 0; ms < 1000; ms += 10 {
		if dx, dy := s.Shake(boom.Add(time.Duration(ms) * time.Millisecond)); dx != 0 || dy != 0 {
			knocked = true
		}
	}
	if !knocked {
		t.Error("the explosion never shook the screen")
	}

	out := s.Outage(boom.Add(time.Minute))
	if out == nil || out(48.86, 2.35) < 0.95 {
		t.Fatal("the target was not ruined")
	}
	if out(40.4, -3.7) != 0 {
		t.Error("the launch site was ruined")
	}
	if s.Busy(k.end().Add(time.Second)) {
		t.Error("still busy after the explosion is over")
	}
}

// drawn collects what Draw puts on a pretend screen where a place's
// cell is simply its vector scaled up.
func drawn(s *State, now time.Time) (cells map[[2]int]rune, lofted bool) {
	cells = map[[2]int]rune{}
	s.Draw(now, 0.001, func(v [3]float64) (int, int, bool) {
		if v[0]*v[0]+v[1]*v[1]+v[2]*v[2] > 1.0001 {
			lofted = true
		}
		return int(v[0] * 1000), int(v[1] * 1000), true
	}, func(x, y int, r rune, _ uint8) { cells[[2]int{x, y}] = r })
	return cells, lofted
}

// TestStrikeIsDrawnInTwoActs: a lofted trail with a head while it flies,
// a fireball afterwards, and nothing once it is over.
func TestStrikeIsDrawnInTwoActs(t *testing.T) {
	s := New()
	k := s.AddStrike(40.4, -3.7, 48.86, 2.35, 200, t0, 3*time.Second)
	has := func(cells map[[2]int]rune, r rune) bool {
		for _, c := range cells {
			if c == r {
				return true
			}
		}
		return false
	}

	if cells, _ := drawn(s, t0.Add(-time.Second)); len(cells) != 0 {
		t.Error("something drawn before launch")
	}
	flying, lofted := drawn(s, t0.Add(1500*time.Millisecond))
	if !has(flying, '*') || !has(flying, '•') {
		t.Error("no missile head or trail in flight")
	}
	if !lofted {
		t.Error("the missile hugs the ground; it should arc above it")
	}
	if has(flying, '█') {
		t.Error("a fireball before detonation")
	}

	burning, _ := drawn(s, k.Detonation().Add(900*time.Millisecond))
	if !has(burning, '█') || !has(burning, '▓') {
		t.Error("no fireball after detonation")
	}
	cooled, _ := drawn(s, k.Detonation().Add(3200*time.Millisecond))
	if has(cooled, '█') {
		t.Error("the fireball is still white-hot when it should have cooled")
	}
	if cells, _ := drawn(s, k.end().Add(time.Millisecond)); len(cells) != 0 {
		t.Error("something is still drawn after it is over")
	}
}

// TestYields: every listed size looks up as itself and is larger than the
// one before, an alias is found whatever its case, an unknown size is
// refused, the default exists, and a flight of no distance takes no time.
func TestYields(t *testing.T) {
	last := 0.0
	for _, name := range YieldNames() {
		proper, km, ok := Yield(name)
		if !ok || proper != name || km <= last {
			t.Errorf("Yield(%q) = (%q, %.0f, %v); want sizes that grow", name, proper, km, ok)
		}
		last = km
	}
	if proper, _, ok := Yield("BigBoy"); !ok || proper != "big" {
		t.Errorf("Yield(BigBoy) = (%q, %v), want big", proper, ok)
	}
	if _, _, ok := Yield("planet-killer"); ok {
		t.Error("an unknown size was accepted")
	}
	if _, _, ok := Yield(DefaultYield); !ok {
		t.Error("the default size does not exist")
	}
	if FlightTime(10, 20, 10, 20) != 0 {
		t.Error("a missile aimed at its own launch site takes time to arrive")
	}
}

// TestQuakeBreaksItsFault: an earthquake beside a fault breaks along it,
// for as far as an earthquake of its size does; one far from any fault is
// only an epicentre. Both stay marked until reset.
func TestQuakeBreaksItsFault(t *testing.T) {
	s := New().SetFaults(faults.FromLines(faults.Line{
		Name: "Long Valley (east)", Kind: faults.StrikeSlip,
		Points: [][2]float64{{10, 0}, {10, 2}, {10, 4}, {10, 6}},
	}))
	s.AddQuake(10.1, 3, 7, t0)
	s.AddQuake(-40, 100, 6, t0)

	marks := s.Epicentres()
	if len(marks) != 2 || !s.Marked() {
		t.Fatalf("%d epicentres marked, want 2", len(marks))
	}
	if marks[0].Fault != "Long Valley" || marks[0].Kind != "strike-slip fault" {
		t.Errorf("broke %q (%s), want Long Valley (strike-slip fault)", marks[0].Fault, marks[0].Kind)
	}
	if marks[1].Fault != "" || marks[1].Kind != "" || marks[1].line != nil {
		t.Errorf("an earthquake far from any fault broke %q", marks[1].Fault)
	}

	// The break is drawn along the fault (latitude 10) and nowhere else,
	// growing while it tears, and is still there long after.
	heavy := func(now time.Time) (n int) {
		s.Draw(now, 0.0005, func(v [3]float64) (int, int, bool) {
			lat := math.Asin(v[1]) * 180 / math.Pi
			lon := math.Atan2(v[2], v[0]) * 180 / math.Pi
			return int(math.Round(lon * 100)), int(math.Round(lat * 100)), true
		}, func(x, y int, r rune, tone uint8) {
			if r != '━' {
				return
			}
			n++
			if y < 990 || y > 1010 || tone > ToneBroken || tone < ToneBreak {
				t.Fatalf("a break cell at row %d in tone %d", y, tone)
			}
		})
		return n
	}
	early, torn, later := heavy(after(0.15)), heavy(after(1.5)), heavy(after(600))
	if early == 0 || early >= torn {
		t.Errorf("the break was %d cells early and %d once torn; it should grow", early, torn)
	}
	if later != torn {
		t.Errorf("the break is %d cells long afterwards, %d when it tore", later, torn)
	}
	// M7 breaks about 40 km: 0.37 degrees of longitude at this latitude.
	if torn < 25 || torn > 50 {
		t.Errorf("an M7 break spans %d hundredths of a degree, want about 37", torn)
	}

	s.Reset()
	if s.Marked() || len(s.Epicentres()) != 0 {
		t.Error("reset left an epicentre marked")
	}
}

// TestWavesCrossTheGround: the faint first wave arrives before the second,
// the second shoves the map sideways, neither passes the distance the
// earthquake is felt, and the ground is still again when it is over.
func TestWavesCrossTheGround(t *testing.T) {
	s := New()
	q := s.AddQuake(0, 0, 8, t0)
	felt := q.Felt * 180 / math.Pi // degrees
	at := func(deg float64) [3]float64 { return geo.UnitVector(0, deg) }

	if s.Tremor(after(-0.1), 0.001) != nil || s.Trembling(after(-0.1)) {
		t.Error("the ground moves before the earthquake")
	}

	half := felt / 2
	first, second := -1.0, -1.0
	shoved := false
	for sec := 0.0; sec < q.Duration.Seconds(); sec += 0.01 {
		tremor := s.Tremor(after(sec), 0.001)
		if tremor == nil {
			t.Fatalf("no waves %.2f s in", sec)
		}
		level, shift := tremor(at(half))
		if level == Tremble && first < 0 {
			first = sec
		}
		if level == Heave && second < 0 {
			second = sec
		}
		shoved = shoved || shift != 0
		if l, _ := tremor(at(felt * 1.05)); l != Still {
			t.Fatalf("%.2f s in, the ground moves past where the earthquake is felt", sec)
		}
		if level != Heave && shift != 0 {
			t.Fatalf("%.2f s in, the map is shoved where the ground is not heaving", sec)
		}
	}
	if first < 0 || second < 0 || first >= second {
		t.Errorf("half-way out the first wave came at %.2f s and the second at %.2f", first, second)
	}
	if !shoved {
		t.Error("an M8 never shoved the map")
	}

	done := q.end().Add(time.Millisecond)
	if s.Tremor(done, 0.001) != nil || s.Trembling(done) {
		t.Error("the ground is still moving after it is over")
	}

	// A small one reddens what it passes but shoves nothing.
	small := New()
	sq := small.AddQuake(0, 0, 4, t0)
	for sec := 0.0; sec < sq.Duration.Seconds(); sec += 0.01 {
		if tremor := small.Tremor(after(sec), 0.0001); tremor != nil {
			if _, shift := tremor(geo.UnitVector(0, 0.02)); shift != 0 {
				t.Fatal("an M4 shoved the map")
			}
		}
	}
}

// TestSeismogram: every reading is within 0..1, the largest falls early in
// the shaking (once the second wave is in), an M4 swings the needle less
// than half as far as an M8.5, and there is no record without an
// earthquake or ten seconds after one.
func TestSeismogram(t *testing.T) {
	peak := func(magnitude float64) float64 {
		s := New()
		q := s.AddQuake(0, 0, magnitude, t0)
		readings, e := s.Seismogram(t0.Add(q.Duration), 200, q.Duration)
		if readings == nil || e.Magnitude != magnitude {
			t.Fatalf("M%v: no record", magnitude)
		}
		most, where := 0.0, 0
		for i, r := range readings {
			if r < 0 || r > 1 {
				t.Fatalf("a reading of %v", r)
			}
			if r > most {
				most, where = r, i
			}
		}
		if where < 30 || where > 120 {
			t.Errorf("M%v: the needle swung furthest at reading %d of 200", magnitude, where)
		}
		return most
	}
	if small, great := peak(4), peak(8.5); small >= great/2 {
		t.Errorf("M4 swings the needle %.2f and M8.5 %.2f", small, great)
	}

	s := New()
	if r, _ := s.Seismogram(t0, 20, time.Second); r != nil {
		t.Error("a record with no earthquake")
	}
	q := s.AddQuake(0, 0, 7, t0)
	if r, _ := s.Seismogram(t0.Add(q.Duration+10*time.Second), 20, time.Second); r != nil {
		t.Error("the seismograph is still recording ten seconds after")
	}
}

// TestOnlyABombBurns: an earthquake breaks a place and does not set it
// alight; under a bomb the place is burnt.
func TestOnlyABombBurns(t *testing.T) {
	s := New()
	s.AddQuake(10, 10, 8, t0)
	s.AddStrike(0, 0, -30, 60, 200, t0, 0)
	burn := s.Burn(after(600))
	if out, fire := burn(10, 10); out <= 0 || fire {
		t.Errorf("at the epicentre: out %.2f, fire %v; want broken, not burnt", out, fire)
	}
	if out, fire := burn(-30, 60); out <= 0 || !fire {
		t.Errorf("under the bomb: out %.2f, fire %v; want burnt", out, fire)
	}
}
