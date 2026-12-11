// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// TUI: The Outbreak: tests
//
// /destruction=virus through the whole app, on the flight clock.

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/world/aviation"
	"github.com/CruzCortes/OLLIN/internal/world/outbreak"
)

// TestOutbreakEndToEnd drives the real path: /destruction=virus starts
// an outbreak where a country's people are, switches its layer on and
// speeds the clock; the heartbeat keeps it running with nothing of it on
// screen; it boards flights; /look describes it; reset ends it and gives
// the clock back.
func TestOutbreakEndToEnd(t *testing.T) {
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

	if reply := ask("/look"); strings.Contains(reply, "outbreak:") {
		t.Errorf("a clean globe reports an outbreak:\n%s", reply)
	}
	if reply := ask("/destruction=virus -speed=sf90"); !strings.Contains(reply, "no outbreak is running") {
		t.Errorf("a speed with no outbreak -> %q", reply)
	}
	if reply := ask("/destruction=virus,-40,-140"); !strings.Contains(reply, "nobody lives near there") || m.plague.Begun() {
		t.Errorf("an outbreak in the open sea -> %q", reply)
	}
	if m.skies.Pace().Rate != aviation.PaceFast.Rate {
		t.Errorf("a refused outbreak left the clock at %q", m.skies.Pace().Says)
	}
	// ...whatever speed the flights had been given.
	ask("/flight -speed=normal")
	if reply := ask("/destruction=virus,-40,-140"); strings.Contains(reply, "time runs") || m.skies.Pace().Rate != aviation.PaceNormal.Rate {
		t.Errorf("a refused outbreak changed the flights' speed to %q: %q", m.skies.Pace().Says, reply)
	}
	if reply := ask("/destruction=virus,nan,nan"); !strings.Contains(reply, "unknown place") {
		t.Errorf("nan,nan -> %q", reply)
	}

	reply := ask("/destruction=virus,china")
	for _, want := range []string{"Virus → China", "each case infects 3 others, 1% die of it", "time runs a day a second", "first cases among"} {
		if !strings.Contains(reply, want) {
			t.Errorf("the reply lacks %q: %q", want, reply)
		}
	}
	if !m.plague.Running() || !m.layers.IsOn(outbreak.ID) || m.skies.Pace().Rate != outbreak.SpeedFast.Rate {
		t.Fatalf("running %v, layer %v, pace %q", m.plague.Running(), m.layers.IsOn(outbreak.ID), m.skies.Pace().Says)
	}
	if cmd := m.layerBeat(); cmd == nil {
		t.Error("no heartbeat while an outbreak runs")
	}
	// It runs with nothing of it on screen.
	ask("/world=virus,off")
	if cmd := m.layerBeat(); cmd == nil {
		t.Error("no heartbeat once the layer is off: the outbreak would stop")
	}

	// A hundred and fifty days, a heartbeat at a time.
	now := time.Now()
	for i := 0; i < 150*5; i++ {
		now = now.Add(outbreakBeat)
		m.stepOutbreak(now)
	}
	r := m.plague.Report()
	if r.Day < 145 || r.World.Ever() < 1e6 || r.Countries < 20 || r.ByAir == 0 || r.World.Dead == 0 {
		t.Errorf("after 150 days: %+v", r)
	}
	if l, _ := m.skies.Ledger(now); l.Totals().Carriers != r.ByAir {
		t.Errorf("the ledger counts %d carriers, the outbreak %d", l.Totals().Carriers, r.ByAir)
	}
	if r.World.Ever() > r.People || r.World.Carrying < 0 {
		t.Errorf("more have had it than there are people: %+v", r)
	}

	if m.plague.Report().Running {
		ask("/world=virus,on")
		_ = m.View()
		if m.painter.OutbreakShown() == 0 {
			t.Error("nothing of the outbreak is drawn with the layer on")
		}
	}
	look := ask("/look")
	for _, want := range []string{"outbreak: day 1", "have it now", "% of the world)", "disease: each case infects 3 others", "most cases: China ", "reached: China day 0, ", " by air", "/destruction=reset clears"} {
		if !strings.Contains(look, want) {
			t.Errorf("/look lacks %q:\n%s", want, look)
		}
	}
	labels, _ := m.tollLines(now)
	if got := strings.Join(labels, "|"); !strings.Contains(got, "OUTBREAK DAY|HAVE IT NOW|HAVE HAD IT|DEAD OF IT") {
		t.Errorf("the readout: %s", got)
	}

	// A second one joins the first; its disease stays.
	if reply = ask("/destruction=virus,brazil -r0=9"); !strings.Contains(reply, "added to the outbreak running") || !strings.Contains(reply, "left as they were") {
		t.Errorf("a second start -> %q", reply)
	}
	if m.plague.Disease().R0 != 3 {
		t.Errorf("the disease changed to r0 %g", m.plague.Disease().R0)
	}
	if reply = ask("/destruction=virus -speed=sf90"); !strings.Contains(reply, "time now runs four days a second") || m.skies.Pace().Rate != outbreak.SpeedSF90.Rate {
		t.Errorf("speed -> %q, pace %q", reply, m.skies.Pace().Says)
	}

	ask("/destruction=reset")
	if m.plague.Begun() || m.skies.Pace().Rate != aviation.PaceNormal.Rate {
		t.Errorf("after reset: begun %v, pace %q", m.plague.Begun(), m.skies.Pace().Says)
	}
	if look = ask("/look"); strings.Contains(look, "outbreak:") {
		t.Errorf("/look still reports an outbreak:\n%s", look)
	}
	if cmd := m.layerBeat(); cmd != nil && !m.flightsShowing() {
		t.Error("the heartbeat goes on after the outbreak is gone")
	}
}

// TestOutbreakFlags: what the command refuses, each with its reason,
// and the edges it takes: -lethal=0, a percent sign, the name "plague".
func TestOutbreakFlags(t *testing.T) {
	m := interactive()
	ask := func(text string) string {
		reply := make(chan string, 1)
		next, _ := m.handleRemote(RemoteMsg{Text: text, Reply: reply})
		m = next.(Model)
		return <-reply
	}
	for cmd, want := range map[string]string{
		"/destruction=virus,china -r0=0.5":      "-r0 wants a number from 1.1 to 18",
		"/destruction=virus,china -r0=lots":     "-r0 wants a number",
		"/destruction=virus,china -lethal=95":   "-lethal wants a percent from 0 to 90",
		"/destruction=virus,china -speed=warp":  "unknown speed: warp",
		"/destruction=virus,china -speed":       "-speed wants one of",
		"/destruction=virus,china -mag=7":       "unknown flag: -mag",
		"/destruction=virus,atlantis":           "unknown place: atlantis",
		"/destruction=virus,china -lethal=0":    "0% die of it",
		"/destruction=plague,india -lethal=50%": "50% die of it",
	} {
		if got := ask(cmd); !strings.Contains(got, want) {
			t.Errorf("%s -> %q, want %q", cmd, got, want)
		}
		ask("/destruction=reset")
	}
}
