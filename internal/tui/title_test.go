// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// TUI: The Title Screen: tests
//
// What the title screen's instruments are told, and leaving it.

package tui

import (
	"math"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/CruzCortes/OLLIN/internal/globe"
)

// titled is the app on its title screen, on a large terminal.
func titled(t *testing.T) Model {
	t.Helper()
	next, _ := New().Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	return next.(Model)
}

// TestTitleFacts: what the title screen's instruments are told is read
// off the globe: the place facing the viewer, and the countries in
// view with the cells each covers.
func TestTitleFacts(t *testing.T) {
	m := titled(t)
	m.globe.RotationY = (-90 - 20) * math.Pi / 180 // facing 20°E: Africa
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	fx := m.titleFacts(now)

	lat, lon := globe.CenterCoord(m.globe)
	if fx.Lat != lat || fx.Lon != lon || math.Abs(fx.Lon-20) > 0.01 {
		t.Errorf("facing %.2f, %.2f; want the middle of the view, 20°E", fx.Lat, fx.Lon)
	}
	if math.Abs(fx.Tilt-m.globe.RotationX*180/math.Pi) > 1e-9 || fx.Spin <= 0 || fx.Zoom != 1 {
		t.Errorf("tilt %.2f, spin %.2f, zoom %.2f", fx.Tilt, fx.Spin, fx.Zoom)
	}
	if fx.GlobeR != m.globe.Radius || fx.GlobeX != 100 || fx.GlobeY != 30 {
		t.Errorf("the globe is at %d,%d radius %.1f", fx.GlobeX, fx.GlobeY, fx.GlobeR)
	}
	// Noon UTC at midsummer: the sun is over the tropic near Greenwich,
	// in view, and it is day at the place facing the viewer.
	if !fx.SunInView || !fx.Daylight || math.Abs(fx.SunLat-23.4) > 0.5 || math.Abs(fx.SunLon) > 2 {
		t.Errorf("the sun is over %.1f, %.1f (in view %v, day %v)", fx.SunLat, fx.SunLon, fx.SunInView, fx.Daylight)
	}

	found := map[string]bool{}
	for _, b := range fx.Found {
		found[b.Name] = true
		if b.X0 > b.X1 || b.Y0 > b.Y1 || b.X1 < 0 || b.X0 >= m.width {
			t.Errorf("%s covers %d,%d to %d,%d", b.Name, b.X0, b.Y0, b.X1, b.Y1)
		}
	}
	for _, want := range []string{"Chad", "Egypt", "Angola"} {
		if !found[want] {
			t.Errorf("%s faces the viewer and was not found", want)
		}
	}
	for _, far := range []string{"Australia", "Mexico"} {
		if found[far] {
			t.Errorf("%s is on the far side and was found", far)
		}
	}
}

// TestTitleScreenShowsInstruments: the title screen carries its tables
// and, facing Africa on a large terminal, locks on to countries.
func TestTitleScreenShowsInstruments(t *testing.T) {
	next, _ := New().Update(tea.WindowSizeMsg{Width: 250, Height: 80})
	m := next.(Model)
	m.globe.RotationY = (-90 - 20) * math.Pi / 180
	view := stripStyles(m.View())
	for _, want := range []string{"VIEW ─", "SUN ─", "SCAN ─", "LOCKS ─", "ENTER: explore", "╚██████╔╝"} {
		if !strings.Contains(view, want) {
			t.Errorf("the title screen does not show %q", want)
		}
	}
	if strings.Contains(view, "0/5") || !strings.Contains(view, "┌─") {
		t.Error("facing Africa, nothing is locked")
	}
}

// TestLeavingTheTitleScreen: ENTER leaves in a fixed number of steps;
// the instruments go at once, the globe view is uncovered behind the
// first ring, and at the end the globe is at rest and the app is
// interactive.
func TestLeavingTheTitleScreen(t *testing.T) {
	m := titled(t)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.phase != phaseStopping || cmd == nil || m.stopProgress() != 0 {
		t.Fatalf("after ENTER: phase %d, progress %.2f", m.phase, m.stopProgress())
	}
	step := func(until float64) {
		for m.phase == phaseStopping && m.stopProgress() < until {
			next, _ = m.Update(frameMsg(time.Now()))
			m = next.(Model)
		}
	}
	step(0.3)
	if v := stripStyles(m.View()); strings.Contains(v, "VIEW ─") || strings.Contains(v, "Type a message") {
		t.Error("a third of the way out: want the tables gone and the globe view not yet shown")
	}
	step(0.9)
	if v := stripStyles(m.View()); !strings.Contains(v, "Type a message") || strings.Contains(v, "ENTER: explore") {
		t.Error("near the end: want the globe view uncovered and the hint gone")
	}
	steps := m.leaveStep
	step(2)
	if m.phase != phaseInteractive || m.velocity != 0 {
		t.Errorf("at the end: phase %d, speed %.4f", m.phase, m.velocity)
	}
	if steps >= leaveSteps || m.leaveStep != leaveSteps {
		t.Errorf("left in %d steps, want %d", m.leaveStep, leaveSteps)
	}
}
