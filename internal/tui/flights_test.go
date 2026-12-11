// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// TUI: Flights: tests
//
// /flight through the whole app, and how long the first flights take.

package tui

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/world/aviation"
)

// TestFlightsEndToEnd drives the real path: /flight launches a tracked
// flight and switches the layer on, /look describes it, an emergency
// changes where it is going, -speed sets the pace, /world=flights fills
// the sky, the ledger is reported and reset, and clear forgets the flight.
func TestFlightsEndToEnd(t *testing.T) {
	m := interactive()
	ask := func(text string) string {
		t.Helper()
		reply := make(chan string, 1)
		next, _ := m.handleRemote(RemoteMsg{Text: text, Reply: reply})
		m = next.(Model)
		select {
		case r := <-reply:
			return r
		default:
			t.Fatalf("%q was not answered", text)
			return ""
		}
	}

	if reply := ask("/look"); strings.Contains(reply, "flights:") {
		t.Errorf("a clean globe reports flights:\n%s", reply)
	}

	reply := ask("/flight=jfk,lhr")
	for _, want := range []string{"OL101 leaves JFK (New York) for LHR (London)", "km", "to watch"} {
		if !strings.Contains(reply, want) {
			t.Errorf("launch reply lacks %q: %q", want, reply)
		}
	}
	if !m.layers.IsOn(aviation.FlightsID) || m.layers.Variant(aviation.FlightsID) != aviation.OnlyTracked {
		t.Error("launching did not switch the layer on, tracked flights only")
	}
	if cmd := m.layerBeat(); cmd == nil {
		t.Error("no heartbeat while flights are showing")
	}

	// Look at New York, so /look has the flight on screen to describe.
	ask("/tp=usa,new york")
	m.anim, m.animNext = nil, nil
	m.globe.RotationX, m.globe.RotationY = 40.6*math.Pi/180, (-90+73.8)*math.Pi/180
	m.View()
	reply = ask("/look")
	for _, want := range []string{"flights:", "tracked flights only: 1", "OL101  JFK to LHR", "% of the way", "aboard", "/flight=clear"} {
		if !strings.Contains(reply, want) {
			t.Errorf("/look lacks %q:\n%s", want, reply)
		}
	}

	reply = ask("/flight=emergency,ol101")
	if !strings.Contains(reply, "OL101 declares an emergency") || !strings.Contains(reply, "nearest airport") {
		t.Errorf("emergency reply: %q", reply)
	}
	if reply = ask("/look"); !strings.Contains(reply, "EMERGENCY") || !strings.Contains(reply, "was going to LHR") {
		t.Errorf("/look after the emergency:\n%s", reply)
	}

	if reply = ask("/flight -speed=sf90"); !strings.Contains(reply, "an hour a second") || m.skies.Pace().Name != "sf90" {
		t.Errorf("speed reply %q, pace %q", reply, m.skies.Pace().Name)
	}

	// The whole sky: about twelve hundred of them.
	ask("/world=flights,on")
	m.View()
	if reply = ask("/look"); !strings.Contains(reply, "in the air (simulated)") {
		t.Errorf("/look with the whole sky on:\n%s", reply)
	}
	if n := len(m.skies.Flights(time.Now())); n < 900 {
		t.Errorf("%d flights in the whole sky", n)
	}

	// The ledger: /look carries its line, /flight=ledger its report, and
	// a reset starts it again.
	if reply = ask("/look"); !strings.Contains(reply, "ledger: ") || !strings.Contains(reply, "people moved") {
		t.Errorf("/look lacks the ledger:\n%s", reply)
	}
	if reply = ask("/flight=ledger"); !strings.Contains(reply, "Who went where since") || !strings.Contains(reply, "BUSIEST AIRPORTS") {
		t.Errorf("/flight=ledger -> %q", reply)
	}
	if reply = ask("/flight=ledger,reset"); !strings.Contains(reply, "starts again") {
		t.Errorf("reset -> %q", reply)
	}
	if l, _ := m.skies.Ledger(time.Now()); l.Totals().Flights > 50 {
		t.Errorf("%d landings straight after a reset", l.Totals().Flights)
	}

	ask("/flight=clear")
	if n := len(m.skies.Tracked(time.Now())); n != 0 {
		t.Errorf("%d tracked flights after clear", n)
	}
	ask("/world=off")
	if cmd := m.layerBeat(); cmd != nil {
		t.Error("the heartbeat goes on with every layer off")
	}
}

// TestFirstFlightsAreQuick: working out the routes (once, the first time
// flights are asked for) must not freeze the screen for long.
func TestFirstFlightsAreQuick(t *testing.T) {
	m := interactive()
	start := time.Now()
	n := len(m.skies.Flights(start))
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("the first %d flights took %v", n, took)
	} else {
		t.Logf("the first %d flights took %v", n, took)
	}
}
