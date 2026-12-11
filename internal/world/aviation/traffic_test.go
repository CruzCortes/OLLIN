// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Air Traffic: tests
//
// Launching, diverting and declaring an emergency on flights, taking a
// source's flight over and giving it back, and the flight clock's pace.

package aviation

import (
	"math"
	"strings"
	"testing"
	"time"
)

// stillSource is a source whose flights never move, to see what Traffic
// does with a source's flights.
type stillSource struct{ flights []Flight }

func (f stillSource) Name() string                { return "still" }
func (f stillSource) Airborne(time.Time) []Flight { return append([]Flight(nil), f.flights...) }

// keeping is a source that hands over the very list it keeps.
type keeping struct{ flights []Flight }

func (k keeping) Name() string                { return "keeping" }
func (k keeping) Airborne(time.Time) []Flight { return k.flights }

// liveSource is a still source that says it reports the real world.
type liveSource struct{ stillSource }

func (liveSource) RealTime() bool { return true }

// midAtlantic is a source with one flight, JFK to LHR, over the ocean.
func midAtlantic() stillSource {
	return stillSource{[]Flight{{
		ID: "QK2417", From: "JFK", To: "LHR", Lat: 50, Lon: -30, Heading: 80,
		Departed: t0.Add(-3 * time.Hour), Arrives: t0.Add(4 * time.Hour), Seats: 300, Aboard: 250,
	}}}
}

// TestLaunch: a launched flight takes the name Peek gave, is tracked,
// leaves from its airport, is about half way after half its time, has
// landed after it, and is forgotten long after; an unknown airport or a
// flight to where it already is gets an error.
func TestLaunch(t *testing.T) {
	tr := NewTraffic(embedded(t), nil, t0)
	if tr.Peek() != "OL101" {
		t.Errorf("the first flight will be %s", tr.Peek())
	}
	f, err := tr.Launch(t0, "jfk", "EGLL")
	if err != nil {
		t.Fatal(err)
	}
	if f.ID != "OL101" || f.From != "JFK" || f.To != "LHR" || !f.Tracked || f.Status != Airborne || f.Aboard <= 0 {
		t.Errorf("launched %+v", f)
	}
	if math.Abs(f.Lat-40.64) > 0.05 || math.Abs(f.Lon+73.78) > 0.05 {
		t.Errorf("it leaves from %.2f, %.2f", f.Lat, f.Lon)
	}
	if hours := f.Arrives.Sub(f.Departed).Hours(); hours < 6 || hours > 8 {
		t.Errorf("JFK to LHR takes %.1f h", hours)
	}
	if tr.Peek() != "OL102" {
		t.Errorf("the next flight will be %s", tr.Peek())
	}

	// Fast pace: ten minutes a second. After 21 real seconds it is 3.5
	// hours out, about half way; after 60 it has landed.
	mid, _ := tr.Find(t0.Add(21*time.Second), "ol101")
	if p := mid.Progress(tr.Time(t0.Add(21 * time.Second))); p < 0.4 || p > 0.6 || mid.Lon < -60 || mid.Lon > -15 {
		t.Errorf("after 3.5 h it is %.0f%% of the way at lon %.1f", p*100, mid.Lon)
	}
	if end, _ := tr.Find(t0.Add(time.Minute), "OL101"); end.Status != Landed {
		t.Errorf("after 10 h it is %s", end.Status)
	}
	// Long after, it is forgotten.
	if list := tr.Tracked(t0.Add(10 * time.Minute)); len(list) != 0 {
		t.Errorf("%d tracked flights long after landing", len(list))
	}

	for _, bad := range [][2]string{{"XXX", "LHR"}, {"JFK", "XXX"}, {"JFK", "KJFK"}} {
		if _, err := tr.Launch(t0, bad[0], bad[1]); err == nil {
			t.Errorf("launched %s to %s", bad[0], bad[1])
		}
	}
}

// TestDivertOwn: a launched flight sent elsewhere turns from where it
// is, stays one flight, keeps where it left from, and remembers where it
// was going; sent back there it is on plan again. An unknown airport, an
// unknown flight and a flight that has landed are errors.
func TestDivertOwn(t *testing.T) {
	tr := NewTraffic(embedded(t), nil, t0)
	tr.Launch(t0, "JFK", "LHR")
	when := t0.Add(21 * time.Second)
	before, _ := tr.Find(when, "OL101")

	f, err := tr.Divert(when, "ol101", "kef")
	if err != nil {
		t.Fatal(err)
	}
	if f.To != "KEF" || f.Planned != "LHR" || f.From != "JFK" || f.Status != Diverted || !f.Tracked {
		t.Errorf("diverted %+v", f)
	}
	if math.Abs(f.Lat-before.Lat) > 1e-6 || math.Abs(f.Lon-before.Lon) > 1e-6 {
		t.Errorf("it jumped from %.2f, %.2f to %.2f, %.2f", before.Lat, before.Lon, f.Lat, f.Lon)
	}
	if list := tr.Tracked(when); len(list) != 1 {
		t.Errorf("%d tracked flights after a divert, want the one", len(list))
	}
	// Sent back to where it was going: on plan again.
	back, err := tr.Divert(when.Add(time.Second), "OL101", "LHR")
	if err != nil || back.Status != Airborne || back.Planned != "" {
		t.Errorf("sent back: %+v, %v", back, err)
	}

	if _, err := tr.Divert(when, "OL101", "XXX"); err == nil {
		t.Error("diverted to an airport nobody has")
	}
	if _, err := tr.Divert(when, "ZZ9999", "KEF"); err == nil {
		t.Error("diverted a flight nobody has")
	}
	if _, err := tr.Divert(t0.Add(5*time.Minute), "OL101", "KEF"); err == nil || !strings.Contains(err.Error(), "landed") {
		t.Errorf("diverted a flight that had landed: %v", err)
	}
}

// TestEmergencyTakesOverASourceFlight: the source's flight is hidden,
// Traffic flies it to the nearest airliner airport from where it was, a
// second emergency does not make a second flight, the list a source
// hands over is left as it was, and Clear gives the flight back.
func TestEmergencyTakesOverASourceFlight(t *testing.T) {
	s := embedded(t)
	tr := NewTraffic(s, midAtlantic(), t0)
	if list := tr.Flights(t0); len(list) != 1 || list[0].Tracked {
		t.Fatalf("before: %+v", list)
	}

	f, err := tr.Emergency(t0, "qk2417")
	if err != nil {
		t.Fatal(err)
	}
	nearest, km := s.Nearest(50, -30, Regional)
	if f.To != nearest.IATA || f.Planned != "LHR" || f.Status != Emergency || f.Aboard != 250 {
		t.Errorf("emergency %+v, want it bound for %s", f, nearest.IATA)
	}
	if hours := f.Arrives.Sub(f.Departed).Hours(); math.Abs(hours-km/cruiseKmH) > 0.01 {
		t.Errorf("it lands in %.2f h, %.0f km away", hours, km)
	}
	list := tr.Flights(t0)
	if len(list) != 1 || !list[0].Tracked || list[0].Status != Emergency {
		t.Errorf("after: %+v, want the one flight, taken over", list)
	}
	// A second emergency on the same flight does not make a second flight.
	if _, err := tr.Emergency(t0.Add(time.Second), "QK2417"); err != nil {
		t.Fatal(err)
	}
	if list := tr.Flights(t0.Add(time.Second)); len(list) != 1 {
		t.Errorf("%d flights after a second emergency, want 1", len(list))
	}

	// What the source handed over was only read: a source that keeps its
	// list finds it as it left it.
	kept := []Flight{{ID: "AA1", To: "LHR", Lat: 50, Lon: -30}, {ID: "BB2", To: "LHR", Lat: 51, Lon: -20}}
	keeper := NewTraffic(s, stillSource{kept}, t0)
	keeper.source = keeping{kept}
	keeper.Divert(t0, "AA1", "KEF")
	keeper.Flights(t0)
	if kept[0].ID != "AA1" || kept[0].To != "LHR" || kept[1].ID != "BB2" {
		t.Errorf("the source's own list was changed: %+v", kept)
	}

	tr.Clear(t0)
	if list := tr.Flights(t0); len(list) != 1 || list[0].Tracked || list[0].To != "LHR" {
		t.Errorf("after clear: %+v, want the source's own flight back", list)
	}
}

// TestPace: flight time starts at the fast pace and runs at the pace
// set, except over a source that reports the real world, where it stays
// on the wall clock.
func TestPace(t *testing.T) {
	tr := NewTraffic(embedded(t), nil, t0)
	if tr.Pace().Name != "fast" || !tr.CanPace() || tr.SourceName() != "none" {
		t.Errorf("starts at %q over %q", tr.Pace().Name, tr.SourceName())
	}
	tr.SetPace(t0, PaceSF90)
	if got := tr.Time(t0.Add(time.Second)).Sub(t0); got != time.Hour {
		t.Errorf("a second at sf90 is %v", got)
	}

	live := NewTraffic(embedded(t), liveSource{midAtlantic()}, t0)
	if live.CanPace() || live.Pace().Rate != 1 {
		t.Errorf("a real-world source runs at %v", live.Pace())
	}
	live.SetPace(t0, PaceSF90)
	if got := live.Time(t0.Add(time.Second)).Sub(t0); got != time.Second {
		t.Errorf("a second of the real world is %v", got)
	}
}
