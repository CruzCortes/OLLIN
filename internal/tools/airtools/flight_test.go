// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Flight Tool: tests
//
// /flight over real traffic and three airports, with the clock held: what
// each request says and asks for, what is refused, and how a flight and
// the ledger are put into words.

package airtools

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
)

// t0 is when the traffic starts.
var t0 = time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

// stubLayers is a layer set with one answer for every layer.
type stubLayers struct {
	on      bool
	variant string
}

func (s stubLayers) IsOn(string) bool      { return s.on }
func (s stubLayers) Variant(string) string { return s.variant }

// airports is New York, London and Reykjavik.
func airports() *aviation.Set {
	return aviation.FromAirports([]aviation.Airport{
		{IATA: "JFK", ICAO: "KJFK", Size: aviation.Hub, Lat: 40.6398, Lon: -73.7789, City: "New York", Name: "John F Kennedy International Airport"},
		{IATA: "LHR", ICAO: "EGLL", Size: aviation.Hub, Lat: 51.4706, Lon: -0.4619, City: "London", Name: "London Heathrow Airport"},
		{IATA: "KEF", Size: aviation.Regional, Lat: 63.985, Lon: -22.6056, City: "Reykjavik", Name: "Keflavik International Airport"},
	})
}

// world is a tool over real traffic that starts at t0 with nothing
// launched, its clock held twenty seconds on.
func world(t *testing.T, layers stubLayers) (*Flight, *aviation.Traffic) {
	t.Helper()
	set := airports()
	traffic := aviation.NewTraffic(set, nil, t0)
	tool := NewFlight(set, traffic, layers)
	tool.now = func() time.Time { return t0.Add(20 * time.Second) } // 3 h 20 min of flight on
	return tool, traffic
}

// run executes the tool and gives back its text and effects.
func run(t *testing.T, tool *Flight, args ...string) (string, []effects.Effect) {
	t.Helper()
	res, err := tool.Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("Execute(%v): %v", args, err)
	}
	return res.Text, res.Effects
}

// TestLaunch: a launch names the flight, its distance and time, and
// switches the flights layer on: tracked flights only when it was off, as
// it was when it was on.
func TestLaunch(t *testing.T) {
	tool, _ := world(t, stubLayers{})
	text, effs := run(t, tool, "jfk", "egll")
	if !strings.HasPrefix(text, "OL101 leaves JFK (New York) for LHR (London): 5,5") || !strings.Contains(text, "6 h 56 min in the air") || !strings.Contains(text, "s to watch") {
		t.Errorf("text = %q", text)
	}
	if len(effs) != 2 {
		t.Fatalf("%d effects, want the launch and the layer", len(effs))
	}
	if fe, ok := effs[0].(effects.FlightEffect); !ok || fe.Op != effects.FlightLaunch || fe.From != "JFK" || fe.To != "LHR" {
		t.Errorf("effect %#v", effs[0])
	}
	// The layer was off: it comes on showing tracked flights only.
	if le, ok := effs[1].(effects.LayerEffect); !ok || !le.On || le.ID != aviation.FlightsID || le.Variant != aviation.OnlyTracked {
		t.Errorf("layer effect %#v", effs[1])
	}

	// With the whole sky already showing, it stays the whole sky.
	tool, _ = world(t, stubLayers{on: true})
	_, effs = run(t, tool, "jfk", "lhr")
	if le := effs[1].(effects.LayerEffect); le.Variant != "" {
		t.Errorf("launching narrowed a layer that was on to %q", le.Variant)
	}
}

// TestLaunchRefusals: a launch that makes no sense is refused in words,
// with no effect.
func TestLaunchRefusals(t *testing.T) {
	tool, _ := world(t, stubLayers{})
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"jfk"}, "a flight needs two airports"},
		{[]string{"jfk", "lhr", "kef"}, "a flight needs two airports"},
		{[]string{"xxx", "lhr"}, "unknown airport: xxx"},
		{[]string{"jfk", "nowhere"}, "unknown airport: nowhere"},
		{[]string{"jfk", "kjfk"}, "two different airports"},
		{[]string{"jfk", "lhr", "-fast"}, "unknown flag: -fast"},
		{[]string{"jfk", "lhr", "-speed=warp"}, "unknown speed: warp"},
	} {
		text, effs := run(t, tool, tc.args...)
		if !strings.Contains(text, tc.want) || len(effs) != 0 {
			t.Errorf("%v -> %q with %d effects, want %q and none", tc.args, text, len(effs), tc.want)
		}
	}
}

// TestDivertAndEmergency: a flight in the air is sent elsewhere or to the
// nearest airport; one that is unknown, already going there or landed is
// not.
func TestDivertAndEmergency(t *testing.T) {
	tool, traffic := world(t, stubLayers{on: true, variant: aviation.OnlyTracked})
	if _, err := traffic.Launch(t0, "JFK", "LHR"); err != nil {
		t.Fatal(err)
	}

	text, effs := run(t, tool, "divert", "ol101", "kef")
	if !strings.HasPrefix(text, "OL101 turns for KEF (Reykjavik) instead of LHR:") || !strings.Contains(text, "to go") {
		t.Errorf("divert text = %q", text)
	}
	if fe, ok := effs[0].(effects.FlightEffect); !ok || fe.Op != effects.FlightDivert || fe.ID != "OL101" || fe.To != "KEF" {
		t.Errorf("divert effect %#v", effs[0])
	}
	if le := effs[1].(effects.LayerEffect); le.Variant != aviation.OnlyTracked {
		t.Errorf("the layer's variant changed to %q", le.Variant)
	}

	text, effs = run(t, tool, "emergency", "OL101")
	if !strings.HasPrefix(text, "OL101 declares an emergency with ") || !strings.Contains(text, "nearest airport KEF") {
		t.Errorf("emergency text = %q", text)
	}
	if fe, ok := effs[0].(effects.FlightEffect); !ok || fe.Op != effects.FlightEmergency || fe.ID != "OL101" {
		t.Errorf("emergency effect %#v", effs[0])
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"divert", "ol101"}, "divert needs a flight and an airport"},
		{[]string{"divert", "zz9999", "kef"}, "no flight is called ZZ9999"},
		{[]string{"divert", "ol101", "xxx"}, "unknown airport: xxx"},
		{[]string{"divert", "ol101", "lhr"}, "OL101 is already going to LHR"},
		{[]string{"emergency"}, "emergency needs a flight"},
		{[]string{"emergency", "zz9999"}, "no flight is called ZZ9999"},
	} {
		text, effs := run(t, tool, tc.args...)
		if !strings.Contains(text, tc.want) || len(effs) != 0 {
			t.Errorf("%v -> %q with %d effects, want %q and none", tc.args, text, len(effs), tc.want)
		}
	}

	// Once it has landed it cannot be changed.
	tool.now = func() time.Time { return t0.Add(2 * time.Minute) }
	if text, effs := run(t, tool, "emergency", "ol101"); !strings.Contains(text, "OL101 has landed at LHR") || len(effs) != 0 {
		t.Errorf("emergency after landing -> %q", text)
	}
}

// TestSpeedListAndClear: -speed alone and with a launch, the panel of
// tracked flights empty and not, and clear.
func TestSpeedListAndClear(t *testing.T) {
	tool, traffic := world(t, stubLayers{})
	text, effs := run(t, tool, "-speed=SF90")
	if text != "flight time now runs an hour a second" || len(effs) != 1 {
		t.Errorf("speed -> %q, %d effects", text, len(effs))
	}
	if fe := effs[0].(effects.FlightEffect); fe.Op != effects.FlightPace || fe.Pace != "sf90" {
		t.Errorf("speed effect %#v", fe)
	}
	// A launch with a speed says how long it takes to watch at that speed.
	text, effs = run(t, tool, "jfk", "lhr", "-speed=sf90")
	if !strings.Contains(text, "(7 s to watch)") || len(effs) != 3 {
		t.Errorf("launch at sf90 -> %q, %d effects", text, len(effs))
	}

	text, effs = run(t, tool)
	if text != "0 tracked   time runs ten minutes a second" {
		t.Errorf("list -> %q", text)
	}
	panel := effs[0].(effects.ShowTextEffect)
	if panel.Title != "Flights" || !strings.Contains(strings.Join(panel.Lines, "\n"), "No tracked flights.") {
		t.Errorf("empty panel: %v", panel.Lines)
	}

	traffic.Launch(t0, "JFK", "LHR")
	_, effs = run(t, tool, "list")
	lines := strings.Join(effs[0].(effects.ShowTextEffect).Lines, "\n")
	for _, want := range []string{"OL101  JFK to LHR", "% of the way at", "lands in 3 h", "aboard"} {
		if !strings.Contains(lines, want) {
			t.Errorf("the list lacks %q:\n%s", want, lines)
		}
	}

	text, effs = run(t, tool, "clear")
	if !strings.Contains(text, "forgotten") || effs[0].(effects.FlightEffect).Op != effects.FlightClear {
		t.Errorf("clear -> %q", text)
	}
	if text, effs := run(t, tool, "clear", "now"); !strings.Contains(text, "clear takes nothing else") || len(effs) != 0 {
		t.Errorf("clear,now -> %q", text)
	}
}

// TestDescribe: one flight in a line, in an emergency and after landing.
func TestDescribe(t *testing.T) {
	f := aviation.Flight{
		ID: "QK2417", From: "JFK", To: "KEF", Planned: "LHR", Lat: 55.5, Lon: -30.25,
		Departed: t0, Arrives: t0.Add(2 * time.Hour), Aboard: 250, Status: aviation.Emergency,
	}
	got := Describe(f, t0.Add(30*time.Minute), aviation.PaceFast)
	want := "QK2417  EMERGENCY  JFK to KEF (was going to LHR)   25% of the way at 55.50, -30.25   lands in 1 h 30 min (9 s to watch)   250 aboard"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	f.Status = aviation.Landed
	if got := Describe(f, t0.Add(3*time.Hour), aviation.PaceFast); !strings.HasPrefix(got, "QK2417  landed at KEF 1 h 0 min ago") {
		t.Errorf("landed: %q", got)
	}
}

// TestBareSpeed: "/flight -speed=sf90" reaches the tool as a bare -speed
// and "sf90" as an argument (the grammar gives the first "=" to the
// command); it means the same as the flag with its value.
func TestBareSpeed(t *testing.T) {
	tool, _ := world(t, stubLayers{})
	text, effs := run(t, tool, "sf90", "-speed")
	if text != "flight time now runs an hour a second" || len(effs) != 1 {
		t.Errorf("-> %q, %d effects", text, len(effs))
	}
	// Listing with a speed sets the speed too.
	text, effs = run(t, tool, "list", "-speed=normal")
	if !strings.HasPrefix(text, "flight time now runs a minute a second") || len(effs) != 2 {
		t.Errorf("list with a speed -> %q, %d effects", text, len(effs))
	}
}

// TestLedgerPanel: the whole record, one airport's, and the reset.
func TestLedgerPanel(t *testing.T) {
	tool, traffic := world(t, stubLayers{})
	traffic.Launch(t0, "JFK", "LHR")
	tool.now = func() time.Time { return t0.Add(time.Minute) } // ten hours on: it has landed

	text, effs := run(t, tool, "ledger")
	if !strings.HasPrefix(text, "ledger: 1 flight landed, ") || !strings.Contains(text, "people moved in 10 h 0 min of flight time") {
		t.Errorf("summary %q", text)
	}
	panel := effs[0].(effects.ShowTextEffect)
	lines := strings.Join(panel.Lines, "\n")
	for _, want := range []string{
		"Landed      1 flight", "Moved       ", "Carriers    none: nothing that spreads is being simulated",
		"BUSIEST AIRPORTS", "JFK (New York)", "LHR (London)", "BUSIEST ROUTES", "JFK to LHR",
		"LATEST LANDINGS", "OL101", "ago",
	} {
		if !strings.Contains(lines, want) {
			t.Errorf("the panel lacks %q:\n%s", want, lines)
		}
	}
	if panel.Title != "Movement Ledger" {
		t.Errorf("title %q", panel.Title)
	}

	text, effs = run(t, tool, "ledger", "lhr")
	if !strings.HasPrefix(text, "LHR: ") || !strings.Contains(text, "people in on 1 flight,") {
		t.Errorf("one airport: %q", text)
	}
	lines = strings.Join(effs[0].(effects.ShowTextEffect).Lines, "\n")
	for _, want := range []string{"London Heathrow Airport", "People in ", "WHERE THOSE WHO LANDED CAME FROM", "JFK (New York)"} {
		if !strings.Contains(lines, want) {
			t.Errorf("the airport's panel lacks %q:\n%s", want, lines)
		}
	}

	text, effs = run(t, tool, "ledger", "reset")
	if !strings.Contains(text, "starts again") || effs[0].(effects.FlightEffect).Op != effects.FlightLedgerReset {
		t.Errorf("reset -> %q", text)
	}
	for _, tc := range [][2]string{{"xxx", "unknown airport: xxx"}} {
		if text, effs := run(t, tool, "ledger", tc[0]); !strings.Contains(text, tc[1]) || len(effs) != 0 {
			t.Errorf("ledger,%s -> %q", tc[0], text)
		}
	}
	if text, _ := run(t, tool, "ledger", "jfk", "lhr"); !strings.Contains(text, "ledger takes one airport") {
		t.Errorf("ledger with two -> %q", text)
	}
}

// TestSpan: lengths of flight time, grouped digits and clipped text.
func TestSpan(t *testing.T) {
	for d, want := range map[time.Duration]string{
		42 * time.Minute: "42 min", 7 * time.Hour: "7 h 0 min", 52 * time.Hour: "2 d 4 h",
	} {
		if got := span(d); got != want {
			t.Errorf("span(%v) = %q, want %q", d, got, want)
		}
	}
	if grouped(-1234567) != "-1,234,567" || clip("abcdef", 4) != "abc…" {
		t.Error("grouped or clip")
	}
}
