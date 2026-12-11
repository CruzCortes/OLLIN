// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Outbreak: tests
//
// On small made-up grids: the grid's edges, the limits of a disease, an
// outbreak from first case to last with nobody lost from the sums, the
// dice, flights, starting in a region, and the layer's marks and speeds.

package outbreak

import (
	"math"
	"testing"
	"time"
)

// t0 is the time every test outbreak starts.
var t0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// island makes a grid: a row of towns one cell apart along the equator
// from longitude 0, then, across open sea, a far town at longitude 100.
func island(towns int, people float64) *Grid {
	return NewGrid(func(visit func(lat, lon, people float64, country int)) {
		for i := 0; i < towns; i++ {
			visit(0.5, float64(i)+0.5, people, i/3)
		}
		visit(0.5, 100.5, people, 99)
		visit(0.2, 100.7, people/2, 98) // the same cell, fewer of another country
	})
}

// days is so many days as a duration.
func days(n float64) time.Duration { return time.Duration(n * 24 * float64(time.Hour)) }

// run advances an outbreak to a day, a quarter-day at a time.
func run(s *State, to float64) {
	for d := 0.0; d <= to; d += 0.25 {
		s.Advance(t0.Add(days(d)))
	}
}

// TestGrid: people in the same cell are added up and the cell takes the
// country of most of them; empty places hold nobody; the poles and the
// date line stay on the grid, east meets west, and counts that are not
// positive numbers are left out.
func TestGrid(t *testing.T) {
	g := island(6, 1000)
	if g.Cells() != 7 || g.world != 7500 {
		t.Fatalf("%d cells, %g people", g.Cells(), g.world)
	}
	far := g.at(0.5, 100.5)
	if far < 0 || g.people[far] != 1500 || g.country[far] != 99 {
		t.Errorf("the far town: cell %d, %g people, country %d", far, g.people[far], g.country[far])
	}
	if g.at(40, 40) != -1 || g.nearest(40, 40, 3) != -1 {
		t.Error("people where nobody lives")
	}
	if c := g.nearest(0.5, 102.5, 3); c != far {
		t.Errorf("the nearest people to just off the far town: cell %d", c)
	}
	if lat, lon := g.centre(far); lat != 0.5 || lon != 100.5 {
		t.Errorf("the far town's middle: %g, %g", lat, lon)
	}
	// The edges of the map do not fall off it, and east meets west.
	edge := NewGrid(func(visit func(lat, lon, people float64, country int)) {
		visit(90, 180, 10, 0)
		visit(-90, -180, 10, 0)
		visit(0, 179.5, 10, 0)
		visit(0, -179.5, 10, 0)
		visit(0, 0, math.NaN(), 0)
		visit(0, 0, -5, 0)
	})
	if edge.Cells() != 4 {
		t.Errorf("%d cells at the edges, want 4", edge.Cells())
	}
	seen := 0
	edge.around(edge.spot[edge.at(0, 179.5)], 1, func(int32) { seen++ })
	if seen != 2 {
		t.Errorf("a cell at the date line sees %d cells round it, want itself and the one across", seen)
	}
}

// TestDisease: the default passes Check, each number out of its limits
// fails it, and Says puts the default in words.
func TestDisease(t *testing.T) {
	if err := Default().Check(); err != nil {
		t.Fatal(err)
	}
	for _, d := range []Disease{
		{R0: 1, Lethal: 0.01, Incubation: 3, Infectious: 5},
		{R0: 30, Lethal: 0.01, Incubation: 3, Infectious: 5},
		{R0: 3, Lethal: 0.95, Incubation: 3, Infectious: 5},
		{R0: 3, Lethal: -0.1, Incubation: 3, Infectious: 5},
		{R0: math.NaN(), Lethal: 0.01, Incubation: 3, Infectious: 5},
		{R0: 3, Lethal: 0.01, Incubation: 0, Infectious: 5},
	} {
		if d.Check() == nil {
			t.Errorf("%+v passed", d)
		}
	}
	if got := Default().Says(); got != "each case infects 3 others, 1% die of it" {
		t.Errorf("says %q", got)
	}
}

// TestOutbreakRunsItsCourse: it starts, grows, crosses to the next town
// by land, never crosses the sea, ends, and nobody is lost from the sums.
func TestOutbreakRunsItsCourse(t *testing.T) {
	g := island(6, 1e6)
	s := New(g)
	if s.Begun() || s.Running() || s.Advance(t0) || s.Report() != (Report{}) {
		t.Fatal("an outbreak before any was started")
	}
	if _, err := s.Start(40, 40, Default(), t0); err != ErrNobody {
		t.Errorf("starting in the sea: %v", err)
	}
	if _, err := s.Start(0.5, 0.5, Disease{R0: 0.5, Infectious: 5, Incubation: 3}, t0); err == nil || s.Begun() {
		t.Error("a disease that cannot spread was started")
	}
	seed, err := s.Start(0.5, 0.5, Default(), t0)
	if err != nil || seed.People != 1e6 || seed.Added || seed.Lat != 0.5 || seed.Lon != 0.5 {
		t.Fatalf("start: %+v, %v", seed, err)
	}
	if r := s.Report(); !r.Running || r.World.Carrying != firstCases || r.Countries != 1 || r.People != 7500000 {
		t.Errorf("at the start: %+v", r)
	}

	run(s, 40)
	early := s.Report()
	if early.Day != 40 || early.World.Ever() < 100 || early.World.Dead != 0 && early.World.Dead > early.World.Ever() {
		t.Errorf("day 40: %+v", early)
	}
	run(s, 600)
	r := s.Report()
	if r.Running {
		t.Fatalf("still running after 600 days: %+v", r)
	}
	// With each case infecting three, about 94 in 100 catch it.
	row := 6e6
	if share := float64(r.World.Ever()) / row; share < 0.90 || share > 0.96 {
		t.Errorf("%.3f of the row had it", share)
	}
	if lethal := float64(r.World.Dead) / float64(r.World.Ever()); math.Abs(lethal-0.01) > 0.001 {
		t.Errorf("%.4f of those who had it died", lethal)
	}
	if r.World.Carrying != 0 || r.Cells != 0 || r.Countries != 2 || r.ByAir != 0 {
		t.Errorf("at the end: %+v", r)
	}
	if h, ok := s.At(0.5, 100.5); ok {
		t.Errorf("it crossed the sea without a flight: %+v", h)
	}
	if h, ok := s.At(0.5, 5.5); !ok || h.Carrying != 0 || h.Had < 0.9 {
		t.Errorf("the last town of the row: %+v, %v", h, ok)
	}
	// Nobody is lost or made: every cell's five counts add up to its people.
	for c := range g.people {
		if sum := s.never[c] + s.caught[c] + s.sick[c] + s.recovered[c] + s.dead[c]; math.Abs(sum-g.people[c]) > 1e-3 {
			t.Errorf("cell %d holds %g people, had %g", c, sum, g.people[c])
		}
	}
	if ev := s.Events(); len(ev) != 2 || ev[0].Day != 0 || ev[1].Country != 1 || ev[1].ByAir || ev[1].Day < 10 {
		t.Errorf("events %+v", ev)
	}
	if w := s.Worst(5); len(w) != 2 || w[0].Ever() < w[1].Ever() || s.Worst(-1) != nil && len(s.Worst(-1)) != 0 {
		t.Errorf("worst %+v", w)
	}
	if s.Advance(t0.Add(days(900))) {
		t.Error("an outbreak that is over went on")
	}

	s.Reset()
	if s.Begun() || !s.HasGrid() {
		t.Error("reset left an outbreak, or lost the grid")
	}
}

// TestSameOutbreakTwice: the dice are the outbreak's own, so the same
// start gives the same report whether stepped or caught up in leaps, and
// one Advance goes no further than maxSteps.
func TestSameOutbreakTwice(t *testing.T) {
	a, b := New(island(6, 1e5)), New(island(6, 1e5))
	a.Start(0.5, 0.5, Default(), t0)
	b.Start(0.5, 0.5, Default(), t0)
	run(a, 200)
	// One comes to the same day in a single leap (several calls: it
	// catches up maxSteps at a time).
	for i := 0; i < 20; i++ {
		b.Advance(t0.Add(days(200)))
	}
	if a.Report() != b.Report() {
		t.Errorf("the same outbreak ran two ways:\n%+v\n%+v", a.Report(), b.Report())
	}
	if b.Behind(t0.Add(days(200))) >= step {
		t.Errorf("still %v behind", b.Behind(t0.Add(days(200))))
	}
	c := New(island(6, 1e5))
	c.Start(0.5, 0.5, Default(), t0)
	if c.Advance(t0.Add(days(1000))); c.Day() != maxSteps/4 {
		t.Errorf("one call went %d days, want %d", c.Day(), maxSteps/4)
	}
}

// TestByAir: carriers board in proportion to how many have it where the
// flight leaves, and start it where they land.
func TestByAir(t *testing.T) {
	s := New(island(6, 1e6))
	if s.Board(0.5, 0.5, 200) != 0 {
		t.Error("carriers before any outbreak")
	}
	s.Start(0.5, 0.5, Default(), t0)
	run(s, 55)
	h, _ := s.At(0.5, 0.5)
	if h.Carrying < 0.01 {
		t.Fatalf("too little of it at day 55 to test with: %+v", h)
	}
	total := 0
	for i := 0; i < 2000; i++ {
		n := s.Board(0.5, 0.5, 200)
		if n < 0 || n > 200 {
			t.Fatalf("%d carriers of 200 aboard", n)
		}
		total += n
	}
	if total == 0 || s.Board(0.5, 100.5, 200) != 0 || s.Board(40, 40, 200) != 0 || s.Board(0.5, 0.5, 0) != 0 {
		t.Errorf("%d carriers in 2000 flights from the town; some from places without it", total)
	}

	s.Land(0.5, 100.5, 3)
	s.Land(40, 40, 2) // an airport nobody lives beside
	s.Land(0.5, 100.5, 0)
	r := s.Report()
	if r.ByAir != 5 {
		t.Errorf("%d by air, want 5", r.ByAir)
	}
	if h, ok := s.At(0.5, 100.5); !ok || h.Carrying <= 0 {
		t.Errorf("the far town after a flight: %+v, %v", h, ok)
	}
	last := s.Events()[len(s.Events())-1]
	if !last.ByAir || last.Country != 99 {
		t.Errorf("the far town's arrival: %+v", last)
	}
	run(s, 200)
	if h, _ := s.At(0.5, 100.5); h.Had < 0.5 {
		t.Errorf("it did not take hold where it landed: %+v", h)
	}
}

// TestStartIn: in a region, it starts where most of the region's people
// are; a second start joins the outbreak and keeps its disease; a region
// without people, or no grid, is ErrNobody.
func TestStartIn(t *testing.T) {
	g := NewGrid(func(visit func(lat, lon, people float64, country int)) {
		visit(10.5, 10.5, 100, 0)
		visit(12.5, 12.5, 9000, 0)
		visit(14.5, 14.5, 50000, 1) // in the box, outside the region
	})
	s := New(g)
	inside := func(lat, lon float64) bool { return lat < 14 }
	seed, err := s.StartIn(10, 15, 10, 15, inside, Default(), t0)
	if err != nil || seed.Lat != 12.5 || seed.People != 9000 {
		t.Errorf("started at %+v, %v", seed, err)
	}
	again, err := s.StartIn(10, 11, 10, 11, inside, Disease{}, t0) // the disease is the first one's
	if err != nil || !again.Added || s.Disease() != Default() {
		t.Errorf("a second start: %+v, %v", again, err)
	}
	if _, err := New(g).StartIn(50, 60, 50, 60, inside, Default(), t0); err != ErrNobody {
		t.Errorf("a region without people: %v", err)
	}
	if _, err := New(nil).Start(0, 0, Default(), t0); err != ErrNobody {
		t.Errorf("no grid: %v", err)
	}
}

// TestDrawAndSpeeds: each share of carriers draws its glyph and tone, a
// place barely touched and left draws nothing, the palette has a colour
// for every tone, speeds are found by name, and the layer's status
// follows the outbreak.
func TestDrawAndSpeeds(t *testing.T) {
	for _, tc := range []struct {
		h    Here
		r    rune
		tone uint8
	}{
		{Here{Carrying: 0.2}, '#', ToneMost},
		{Here{Carrying: 0.03}, '*', ToneMany},
		{Here{Carrying: 0.004}, ':', ToneSome},
		{Here{Carrying: 0.00001}, '·', ToneFew},
		{Here{Had: 0.6}, '·', ToneGone},
	} {
		m, ok := Draw(tc.h)
		if !ok || m.Glyph != tc.r || m.Tone != tc.tone || m.Fill <= 0 || m.Fill > 1 {
			t.Errorf("%+v drawn as %+v, %v", tc.h, m, ok)
		}
	}
	if _, ok := Draw(Here{Had: 0.001}); ok {
		t.Error("a place barely touched and left is marked")
	}
	if len(Palette()) != int(tones) {
		t.Errorf("%d colours for %d tones", len(Palette()), tones)
	}
	if s, ok := SpeedNamed(" SF90 "); !ok || s.Rate != 4*86400 {
		t.Errorf("sf90: %+v, %v", s, ok)
	}
	if _, ok := SpeedNamed("warp"); ok {
		t.Error("warp is a speed")
	}
	s := New(island(3, 1e5))
	if l := s.Layer(); l.ID != ID || l.Status() != "no outbreak" {
		t.Errorf("layer %+v says %q", l.ID, l.Status())
	}
	s.Start(0.5, 0.5, Default(), t0)
	run(s, 12)
	if got := s.Layer().Status(); got != "day 12" {
		t.Errorf("status %q", got)
	}
}

// TestStartsWhereAsked: a start at a place with people is there, not in
// the bigger town next door; only an empty place looks further.
func TestStartsWhereAsked(t *testing.T) {
	g := NewGrid(func(visit func(lat, lon, people float64, country int)) {
		visit(0.5, 0.5, 500, 0)
		visit(0.5, 1.5, 9e6, 0)
	})
	s := New(g)
	if seed, err := s.Start(0.5, 0.5, Default(), t0); err != nil || seed.People != 500 {
		t.Errorf("started among %d people, %v", seed.People, err)
	}
	if seed, _ := New(g).Start(0.5, -1.5, Default(), t0); seed.People != 500 {
		t.Errorf("from two cells west of the village it started among %d", seed.People)
	}
}
