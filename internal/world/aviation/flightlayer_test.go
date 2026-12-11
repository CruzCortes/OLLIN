// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Flights Layer: tests
//
// How flights are drawn for a view: the arrow for a heading, tracked
// flights with their names and ways ahead, thinning from far out, and
// the layer's descriptor.

package aviation

import (
	"strings"
	"testing"
)

// flatFlights is flat (layer_test.go) as a FlightView.
func flatFlights(w, h int, lat, lon, span float64) FlightView {
	v := flat(w, h, lat, lon, span)
	return FlightView{W: w, H: h, Point: v.Point, Span: span}
}

// TestArrows: a flight is drawn as one arrow, in the traffic tone,
// pointing the way it heads on screen, for each of the eight ways.
func TestArrows(t *testing.T) {
	s := FromAirports(sample())
	v := flatFlights(60, 30, 0, 0, 0.5)
	for heading, want := range map[float64]rune{0: '↑', 45: '↗', 90: '→', 135: '↘', 180: '↓', 225: '↙', 270: '←', 315: '↖'} {
		marks, shown := s.TraceFlights(v, []Flight{{ID: "AB1234", Lat: 0, Lon: 0, Heading: heading}})
		if shown != 1 || len(marks) != 1 || marks[0].Glyph != want || marks[0].Tone != ToneTraffic {
			t.Errorf("heading %.0f drawn %+v, want %q in the traffic tone", heading, marks, want)
		}
		if !IsFlight(marks[0].Glyph) {
			t.Errorf("%q is not known as an aircraft", marks[0].Glyph)
		}
	}
}

// TestTrackedFlights: a tracked flight is named, coloured by what has
// happened to it, drawn over the traffic, and has its way ahead dotted;
// a landed one is not drawn, and tracked-only leaves the traffic out.
func TestTrackedFlights(t *testing.T) {
	s := FromAirports(sample())
	v := flatFlights(120, 40, 45, -40, 1)
	flights := []Flight{
		{ID: "QK2417", Lat: 45, Lon: -40, Heading: 90},
		{ID: "OL101", From: "JFK", To: "LHR", Lat: 45, Lon: -40, Heading: 80, Tracked: true},
		{ID: "OL102", From: "JFK", To: "LHR", Lat: 51.47, Lon: -0.46, Status: Landed, Tracked: true},
	}
	marks, shown := s.TraceFlights(v, flights)
	if shown != 2 {
		t.Errorf("%d aircraft shown, want the traffic and the tracked one (not the landed)", shown)
	}
	rows := text(marks, v.W, v.H)
	if !strings.Contains(strings.Join(rows, "\n"), "OL101") {
		t.Error("the tracked flight is not named")
	}
	if strings.Contains(strings.Join(rows, "\n"), "OL102") {
		t.Error("the landed flight is drawn")
	}
	// The last mark on the flight's cell is the tracked one: it is on top.
	var top Mark
	dots := 0
	for _, m := range marks {
		if m.X == 60 && m.Y == 20 {
			top = m
		}
		if m.Tone == ToneRoute {
			dots++
			if m.Glyph != routeDot {
				t.Fatalf("the way ahead is drawn with %q", m.Glyph)
			}
		}
	}
	if top.Tone != ToneTracked {
		t.Errorf("the shared cell is in tone %d, want the tracked flight's", top.Tone)
	}
	if dots < 20 {
		t.Errorf("%d dots of way ahead, want a line to London", dots)
	}

	for status, tone := range map[Status]uint8{Diverted: ToneDiverted, Emergency: ToneEmergency} {
		flights[1].Status = status
		marks, _ := s.TraceFlights(v, flights[1:2])
		found := false
		for _, m := range marks {
			found = found || (IsFlight(m.Glyph) && m.Tone == tone)
		}
		if !found {
			t.Errorf("a flight that is %s is not in its colour", status)
		}
	}

	v.TrackedOnly = true
	flights[1].Status = Airborne
	if _, shown := s.TraceFlights(v, flights); shown != 1 {
		t.Errorf("%d shown with tracked only, want 1", shown)
	}
}

// TestTrafficThinsFromFarOut: from close in all the traffic is drawn,
// from far out about half of it and as many each time; nothing is drawn
// behind the Earth or for a view with no size.
func TestTrafficThinsFromFarOut(t *testing.T) {
	s := FromAirports(sample())
	var flights []Flight
	for i := 0; i < 40; i++ {
		flights = append(flights, Flight{ID: "AA10" + string(rune('0'+i/10)) + string(rune('0'+i%10)), Lat: float64(i) - 20, Lon: float64(i)})
	}
	near, far := flatFlights(200, 100, 0, 20, 0.5), flatFlights(200, 100, 0, 20, 2)
	_, all := s.TraceFlights(near, flights)
	_, some := s.TraceFlights(far, flights)
	_, again := s.TraceFlights(far, flights)
	if all != 40 || some < 10 || some > 30 || some != again {
		t.Errorf("%d near, %d and %d from far out; want all 40, then the same half", all, some, again)
	}

	back := near
	back.Point = func([3]float64) (int, int, bool) { return 5, 5, false }
	if marks, shown := s.TraceFlights(back, flights); len(marks) != 0 || shown != 0 {
		t.Error("flights behind the Earth are drawn")
	}
	if marks, _ := s.TraceFlights(FlightView{}, flights); marks != nil {
		t.Error("marks for a view with no size")
	}
}

// TestFlightsLayer: the descriptor names the layer and its variant, and
// its status says where the flights come from and how fast time runs;
// InWords puts the comma in a count.
func TestFlightsLayer(t *testing.T) {
	l := NewTraffic(FromAirports(sample()), nil, t0).FlightsLayer()
	if l.ID != "flights" {
		t.Errorf("ID %q", l.ID)
	}
	if _, ok := l.VariantNamed("tracked"); !ok {
		t.Error("no -tracked variant")
	}
	if got := l.Status(); got != "none, time runs ten minutes a second" {
		t.Errorf("status %q", got)
	}
	if InWords(1204) != "1,204 in the air" || InWords(-123) != "-123 in the air" {
		t.Errorf("InWords: %q, %q", InWords(1204), InWords(-123))
	}
}
