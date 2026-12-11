// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Flights, Paths, Clock, Routes and the Simulated Source: tests
//
// The geometry of a great circle, a leg flown along one, the flight
// clock, the routes worked out between the embedded airports, and the
// flights the simulated source makes of them.

package aviation

import (
	"math"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/res"
)

// t0 is the instant the package's tests start from; none reads the wall
// clock.
var t0 = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

// TestSphere: a quarter of the equator is the right length and half way
// along it is at 0, 45; headings point the right way, and the heading to
// the same place is 0. The heading from the pole is only called, not
// checked.
func TestSphere(t *testing.T) {
	a, b := vecOf(0, 0), vecOf(0, 90)
	if km := kmBetween(a, b); math.Abs(km-earthKm*math.Pi/2) > 1 {
		t.Errorf("a quarter of the equator is %.0f km", km)
	}
	lat, lon := latLon(along(a, b, 0.5))
	if math.Abs(lat) > 1e-9 || math.Abs(lon-45) > 1e-9 {
		t.Errorf("half way is %.3f, %.3f; want 0, 45", lat, lon)
	}
	for _, tc := range []struct {
		to   vec
		want float64
	}{{vecOf(0, 10), 90}, {vecOf(10, 0), 0}, {vecOf(0, -10), 270}, {vecOf(-10, 0), 180}} {
		if h := heading(a, tc.to); math.Abs(h-tc.want) > 1e-6 {
			t.Errorf("heading %.2f, want %.0f", h, tc.want)
		}
	}
	// New York to London leaves heading north-east, not due east.
	if h := heading(vecOf(40.64, -73.78), vecOf(51.47, -0.46)); h < 40 || h > 60 {
		t.Errorf("JFK to LHR leaves heading %.0f, want about 51", h)
	}
	if h := heading(a, a); h != 0 {
		t.Errorf("heading to the same place is %.2f", h)
	}
	heading(vecOf(90, 0), a) // at the pole: must not panic
}

// TestLeg: a leg is at its start before it leaves, a third of the way
// along and heading for its end a third of the way through, and landed
// at its end afterwards; a flight with no times has no progress.
func TestLeg(t *testing.T) {
	l := leg{id: "X1", from: "AAA", to: "BBB", a: vecOf(0, 0), b: vecOf(0, 60), departed: t0, duration: 6 * time.Hour, seats: 100, aboard: 80}
	f := l.flight(t0.Add(2 * time.Hour))
	if math.Abs(f.Lon-20) > 1e-6 || math.Abs(f.Lat) > 1e-6 || f.Status != Airborne || math.Abs(f.Heading-90) > 1e-6 {
		t.Errorf("a third of the way: %+v", f)
	}
	if p := f.Progress(t0.Add(2 * time.Hour)); math.Abs(p-1.0/3) > 1e-9 {
		t.Errorf("progress %.3f, want a third", p)
	}
	if f := l.flight(t0.Add(-time.Hour)); f.Lon != 0 {
		t.Errorf("before leaving it is at %.2f", f.Lon)
	}
	if f := l.flight(t0.Add(7 * time.Hour)); f.Status != Landed || math.Abs(f.Lon-60) > 1e-6 {
		t.Errorf("after landing: %+v", f)
	}
	if (Flight{}).Progress(t0) != 0 {
		t.Error("a flight with no times has progress")
	}
}

// TestClock: flight time runs at the pace, a change of pace carries on
// from where time had got to, and a pace is found by its name alone.
func TestClock(t *testing.T) {
	c := newClock(t0, PaceFast)
	if got := c.at(t0.Add(time.Second)).Sub(t0); got != 10*time.Minute {
		t.Errorf("a second at fast is %v, want 10 min", got)
	}
	c.setPace(t0.Add(time.Second), PaceSF90)
	if got := c.at(t0.Add(2 * time.Second)).Sub(t0); got != 70*time.Minute {
		t.Errorf("after a second at fast and one at sf90: %v, want 70 min", got)
	}
	if p, ok := PaceNamed(" SF90 "); !ok || p.Rate != 3600 {
		t.Error("sf90 not found by name")
	}
	if _, ok := PaceNamed("warp"); ok {
		t.Error("found a pace nobody defined")
	}
}

// embedded loads the airport list built into OLLIN.
func embedded(t testing.TB) *Set {
	s, err := Load(res.Airports)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestNetwork: over the embedded airports every airport is on a route,
// no route is shorter than the shortest hop or busier than the cap, the
// routes put about the number asked for in the air, hundreds of them are
// long-haul, the same input gives the same number of routes (one is
// compared), and no airports give no routes.
func TestNetwork(t *testing.T) {
	s := embedded(t)
	n := BuildNetwork(s, nil, 1200)
	if len(n.Routes) < s.Len()/2 || len(n.Routes) > 12*s.Len() {
		t.Fatalf("%d routes for %d airports", len(n.Routes), s.Len())
	}
	links := make([]int, s.Len())
	inAir, far := 0.0, 0
	for _, r := range n.Routes {
		if r.A >= r.B || r.Km < minRouteKm || r.PerDay <= 0 || r.PerDay > maxPerDay {
			t.Fatalf("a bad route: %+v", r)
		}
		links[r.A]++
		links[r.B]++
		inAir += 2 * r.PerDay * FlightTime(r.Km).Hours() / 24
		if r.Km >= farKm {
			far++
		}
	}
	for i, k := range links {
		if k == 0 {
			t.Fatalf("%s is on no route", s.All()[i].IATA)
		}
	}
	if math.Abs(inAir-1200) > 60 {
		t.Errorf("the routes put %.0f in the air, want about 1200", inAir)
	}
	if far < 100 {
		t.Errorf("%d long-haul routes, want hundreds", far)
	}
	again := BuildNetwork(s, nil, 1200)
	if len(again.Routes) != len(n.Routes) || again.Routes[len(again.Routes)/2] != n.Routes[len(n.Routes)/2] {
		t.Error("the same airports gave different routes")
	}
	if got := BuildNetwork(FromAirports(nil), nil, 100); len(got.Routes) != 0 {
		t.Error("routes between no airports")
	}
}

// TestSimulatedSource: the default source is the simulated one; about
// the right number in the air, every flight between two real airports,
// inside its own times and on its route; no two in the air sharing a
// name; the same instant giving the same number of flights (one is
// compared); the flights moving on with time; and an unknown source name
// refused.
func TestSimulatedSource(t *testing.T) {
	s := embedded(t)
	src, err := OpenSource("", Deps{Airports: s})
	if err != nil {
		t.Fatal(err)
	}
	if src.Name() != "simulated" {
		t.Errorf("the default source is %q", src.Name())
	}
	flights := src.Airborne(t0)
	if len(flights) < 900 || len(flights) > 1500 {
		t.Fatalf("%d flights in the air, want about 1200", len(flights))
	}
	names := map[string]int{}
	for _, f := range flights {
		a, okA := s.Find(f.From)
		b, okB := s.Find(f.To)
		if !okA || !okB || f.Status != Airborne || f.Aboard <= 0 || f.Aboard > f.Seats || len(f.ID) != 7 {
			t.Fatalf("a bad flight: %+v", f)
		}
		if !f.Departed.Before(t0.Add(time.Nanosecond)) || !f.Arrives.After(t0) {
			t.Fatalf("%s is in the air outside its own times: %+v", f.ID, f)
		}
		// On the way: its distances to the two ends add up to the route's
		// length, within a kilometre.
		whole := kmBetween(a.at, b.at)
		here := vecOf(f.Lat, f.Lon)
		if kmBetween(a.at, here)+kmBetween(here, b.at) > whole+1 {
			t.Fatalf("%s is off its route", f.ID)
		}
		names[f.ID]++
	}
	if dup := len(flights) - len(names); dup != 0 {
		t.Errorf("%d of %d flights share a name with another", dup, len(flights))
	}
	// Over a day of the world, at any instant, never two of one name.
	for h := 0; h < 48; h++ {
		seen := map[string]bool{}
		for _, f := range src.Airborne(t0.Add(time.Duration(h) * 31 * time.Minute)) {
			if seen[f.ID] {
				t.Fatalf("two flights are called %s at once", f.ID)
			}
			seen[f.ID] = true
		}
	}

	again := src.Airborne(t0)
	if len(again) != len(flights) || again[len(again)/2] != flights[len(flights)/2] {
		t.Error("the same instant gave different flights")
	}
	later := src.Airborne(t0.Add(30 * time.Minute))
	moved := 0
	at := map[string]Flight{}
	for _, f := range flights {
		at[f.ID] = f
	}
	for _, f := range later {
		if was, ok := at[f.ID]; ok && was.From == f.From && (was.Lat != f.Lat || was.Lon != f.Lon) {
			moved++
		}
	}
	if moved < len(flights)/3 {
		t.Errorf("only %d flights moved in half an hour", moved)
	}

	if _, err := OpenSource("nonesuch", Deps{Airports: s}); err == nil {
		t.Error("opened a source nobody registered")
	}
}

// BenchmarkAirborne: working out everything in the air at one instant,
// a minute later each time.
func BenchmarkAirborne(b *testing.B) {
	src := NewSimulated(BuildNetwork(embedded(b), nil, simulatedAirborne))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		src.Airborne(t0.Add(time.Duration(i) * time.Minute))
	}
}

// TestGatewaysCarryTheTraffic: every main gateway is a hub in the list;
// and with fifty times the people round Dhaka as round any other
// airport, Dhaka is no gateway, at least half as many airports as there
// are gateways have more flights than it, and the busiest of all is a
// gateway.
func TestGatewaysCarryTheTraffic(t *testing.T) {
	s := embedded(t)
	for code := range gateways {
		if a, ok := s.Find(code); !ok || a.Size != Hub {
			t.Errorf("gateway %s is not a hub in the airport list", code)
		}
	}
	crowded := func(a *Airport) float64 { // Dhaka far more crowded than the rest
		if a.IATA == "DAC" {
			return 50e6
		}
		return 1e6
	}
	n := BuildNetwork(s, crowded, simulatedAirborne)
	all := s.All()
	flights := make([]float64, len(all))
	for _, r := range n.Routes {
		flights[r.A] += r.PerDay
		flights[r.B] += r.PerDay
	}
	dac, _ := s.Find("DAC")
	busier := 0
	for i := range all {
		if flights[i] > flights[s.byCode["DAC"]] {
			busier++
		}
	}
	if busier < len(gateways)/2 || gateways[dac.IATA] {
		t.Errorf("only %d airports are busier than Dhaka", busier)
	}
	top, most := 0, 0.0
	for i := range all {
		if flights[i] > most {
			top, most = i, flights[i]
		}
	}
	if !gateways[all[top].IATA] {
		t.Errorf("the busiest airport is %s, not a main gateway", all[top].IATA)
	}
}
