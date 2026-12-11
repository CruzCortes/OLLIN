// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// TUI: The Focus View: tests
//
// /focus through the whole app: arriving, the keys, the flags, the world
// layers on the ground, and leaving.

package tui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/internal/world/faults"
)

// TestFocusEndToEnd drives the real path: /focus flies the globe to the
// place, the close view opens when it lands, keys fly the camera, flags
// change what is shown, /data draws over the ground, /look describes it,
// a second /focus travels inside the view, and Esc or /tp gives the
// globe back.
func TestFocusEndToEnd(t *testing.T) {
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
	key := func(k string) {
		t.Helper()
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		switch k {
		case "up":
			msg = tea.KeyMsg{Type: tea.KeyUp}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		}
		next, _ := m.handleKey(msg)
		m = next.(Model)
	}
	land := func() {
		t.Helper()
		for i := 0; i < 200 && m.anim != nil; i++ {
			m.stepTeleport(time.Now())
		}
		if m.anim != nil {
			t.Fatal("the flight never landed")
		}
	}

	if reply := ask("/focus -track"); !strings.Contains(reply, "the focus view is not open") {
		t.Errorf("flags with no view open -> %q", reply)
	}
	if reply := ask("/focus=off"); !strings.Contains(reply, "not open") {
		t.Errorf("/focus=off with nothing open -> %q", reply)
	}

	// The whole world is there by name.
	for cmd, want := range map[string]string{
		"/focus=british columbia,canada": "Focus → British Columbia",
		"/focus=vancouver,canada":        "Focus → Vancouver",
		"/focus=mexico":                  "Focus → Mexico",
		"/focus=sonora":                  "Focus → Sonora",
		"/focus=france":                  "Focus → France",
		"/focus=nepal":                   "Focus → Nepal",
		"/focus=sapporo,japan":           "Focus → Sapporo, Hokkaid",
		"/focus=zurich,switzerland":      "Focus → Zurich, Z",
		"/focus=bayern,germany":          "Focus → Bayern",
		"/focus=queensland":              "Focus → Queensland",
		"/focus=-33.9,18.4":              "Focus → -33.9, 18.4",
		"/focus=atlantis,france":         "no state or city called atlantis in France",
	} {
		if reply := ask(cmd); !strings.Contains(reply, want) {
			t.Errorf("%s -> %q", cmd, reply)
		}
	}
	m.closeUp.pending, m.anim = nil, nil

	if reply := ask("/focus=colorado,usa"); !strings.Contains(reply, "Focus → Colorado") {
		t.Fatalf("/focus=colorado,usa -> %q", reply)
	}
	if m.closeUp.on || m.closeUp.pending == nil || m.anim == nil || !m.busy(time.Now()) {
		t.Fatal("the globe is not on its way there")
	}
	if reply := ask("/look"); !strings.Contains(reply, "on the way to Colorado") {
		t.Errorf("/look on the way:\n%s", reply)
	}
	land()
	if !m.closeUp.on || m.closeUp.pending != nil {
		t.Fatal("the close view did not open on landing")
	}
	if m.layerBeat() == nil {
		t.Error("no heartbeat while the lattice is live")
	}
	if got := stripStyles(m.View()); !strings.Contains(got, "FOCUS") || !strings.Contains(got, "Colorado") {
		t.Error("the close view's readout is not on screen")
	}

	cam := m.closeUp.view.Cam
	key("up")
	key("q")
	key("x")
	now := m.closeUp.view.Cam
	if now.Lat <= cam.Lat || now.Span >= cam.Span || now.Heading != 345 {
		t.Errorf("the keys left the camera at %+v (from %+v)", now, cam)
	}
	// The camera by command: closer, turned, looking further down.
	ask("/focus -span=20 -heading=45 -tilt=70")
	if c := m.closeUp.view.Cam; c.Span != 20 || c.Heading != 45 || c.Tilt != 70 {
		t.Errorf("-span -heading -tilt left the camera at %+v", c)
	}
	if reply := ask("/focus -tilt=95"); !strings.Contains(reply, "-tilt is a number from 14 to 80") {
		t.Errorf("-tilt=95 -> %q", reply)
	}
	// A data set is drawn over the ground, with its key, and goes away.
	dir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	if reply := ask("/data=" + dir + "/newyork-links.json"); !strings.Contains(reply, "Example network") {
		t.Errorf("/data in the focus view -> %q", reply)
	}
	if got := stripStyles(m.View()); !m.closeUp.showing() || !strings.Contains(got, "EXAMPLE NETWORK") || !strings.Contains(got, "Reach") {
		t.Error("the data set's key is not on the close view")
	}
	ask("/data=off")
	if got := stripStyles(m.View()); strings.Contains(got, "EXAMPLE NETWORK") {
		t.Error("/data=off left the key up")
	}

	key("t")
	if !m.closeUp.view.Track {
		t.Error("t did not start the tracker")
	}

	reply := ask("/focus -hide=labels.peaks.shading.buildings.nonsense -track=off")
	v := m.closeUp.view
	if v.Labels || v.Shown("peaks") || v.Track || v.Shading {
		t.Errorf("flags left labels %v, peaks %v, track %v, shading %v", v.Labels, v.Shown("peaks"), v.Track, v.Shading)
	}
	if !strings.Contains(reply, "no layer called buildings") || !strings.Contains(reply, "no layer called nonsense") {
		t.Errorf("the reply does not say what could not be done: %q", reply)
	}
	look := ask("/look")
	for _, want := range []string{"focus:", "Colorado", "off: labels, shading, tracking", "/focus=off returns"} {
		if !strings.Contains(look, want) {
			t.Errorf("/look lacks %q:\n%s", want, look)
		}
	}

	// Somewhere else, already close up: it travels there inside the
	// view, turning to face the way first, and no globe flight is made.
	key("n")
	if reply := ask("/focus=denver,colorado,usa"); !strings.Contains(reply, "Focus → Denver, Colorado") ||
		m.closeUp.pending != nil || m.closeUp.label != "Denver, Colorado" || m.anim != nil {
		t.Errorf("/focus=denver from close up -> %q, label %q", reply, m.closeUp.label)
	}
	if !m.closeUp.view.Travelling() || !m.busy(time.Now()) {
		t.Error("no journey is under way")
	}
	m.closeUp.view.Paint(screen.NewFrame(m.styles, 120, 40), m.closeUp.looks, time.Now().Add(10*time.Second))
	if cam := m.closeUp.view.Cam; m.closeUp.view.Travelling() || cam.Lat < 39.7 || cam.Lat > 39.9 || cam.Span > 100 {
		t.Errorf("the journey ended with the camera at %+v", cam)
	}
	// The same place from further off: -span is kept with "here".
	ask("/focus=here -span=300")
	m.closeUp.view.Paint(screen.NewFrame(m.styles, 120, 40), m.closeUp.looks, time.Now().Add(20*time.Second))
	if cam := m.closeUp.view.Cam; cam.Span < 299 || cam.Span > 301 || cam.Lat < 39.7 || cam.Lat > 39.9 {
		t.Errorf("/focus=here -span=300 left the camera at %+v", cam)
	}
	// Across an ocean, still inside the view.
	if reply := ask("/focus=48.8,2.3"); !strings.Contains(reply, "Focus → 48.8, 2.3") || !m.closeUp.on || m.anim != nil {
		t.Errorf("a position in Europe -> %q", reply)
	}
	m.closeUp.view.Paint(screen.NewFrame(m.styles, 120, 40), m.closeUp.looks, time.Now().Add(20*time.Second))
	if cam := m.closeUp.view.Cam; cam.Lat < 48.7 || cam.Lat > 48.9 || cam.Lon < 2.2 || cam.Lon > 2.4 {
		t.Errorf("the journey to Paris ended with the camera at %+v", cam)
	}

	key("esc")
	if m.closeUp.on || m.phase != phaseInteractive {
		t.Fatalf("esc left on=%v phase=%v", m.closeUp.on, m.phase)
	}
	if strings.Contains(ask("/look"), "focus:") {
		t.Error("/look still reports a focus view")
	}

	// /tp from close up is the globe's: it closes the view.
	ask("/focus=usa")
	land()
	ask("/tp=mexico")
	if m.closeUp.on {
		t.Error("/tp left the close view open over the flight")
	}
}

// TestFocusWorldLayers: /world works in the focus view. The fault lines
// are drawn on the ground in the globe's colours, with their variants,
// and the day/night cycle darkens the land and lights its cities.
func TestFocusWorldLayers(t *testing.T) {
	m := interactive()
	m.width, m.height = 130, 40
	m.openFocus(effects.FocusEffect{Lat: 34.05, Lon: -118.25, SpanKm: 400, Label: "Los Angeles"}, time.Now().Add(-5*time.Second))
	send := func(text string) {
		t.Helper()
		next, _ := m.handleSend(text)
		m = next.(Model)
	}
	const red, yellow = "38;2;229;72;77", "38;2;230;217;163"
	layers := func() string {
		_, figures := m.focusRows()
		return figures[len(figures)-1]
	}

	if out := m.View(); strings.Contains(out, red) || strings.Contains(out, yellow) || strings.Contains(layers(), "faults") {
		t.Fatal("fault lines before they were asked for")
	}
	send("/world=faults,on")
	if out := m.View(); !strings.Contains(out, red) || !strings.Contains(out, yellow) || !strings.Contains(layers(), "faults") {
		t.Errorf("/world=faults,on drew no fault lines on the ground (layers: %s)", layers())
	}
	send("/world=faults,on -main")
	if out := m.View(); !strings.Contains(out, red) || strings.Contains(out, yellow) {
		t.Error("-main did not leave the plate boundary alone on the ground")
	}
	send("/focus -hide=faults")
	if out := m.View(); m.layers.IsOn(faults.ID) || strings.Contains(out, red) {
		t.Error("/focus -hide=faults did not switch the world layer off")
	}
	send("/focus -show=faults")
	if !m.layers.IsOn(faults.ID) {
		t.Error("/focus -show=faults did not switch the world layer on")
	}

	// Night: midnight in Los Angeles, and noon.
	send("/world=faults,off")
	c := m.closeUp
	paint := func(strength float64, at time.Time) string {
		c.world(m.layers, strength, at)
		f := screen.NewFrame(m.styles, m.width, m.height)
		c.view.Paint(f, c.looks, time.Now())
		return f.ANSI()
	}
	midnight := time.Date(2026, 1, 15, 8, 0, 0, 0, time.UTC)
	const cityLight, navy = "38;2;255;227;147", "48;2;12;17;34"
	night := paint(1, midnight)
	if !strings.Contains(night, cityLight) || !strings.Contains(night, navy) || !strings.Contains(layers(), "night") {
		t.Errorf("midnight over Los Angeles: no city lights or no dark land (layers: %s)", layers())
	}
	if day := paint(1, midnight.Add(12*time.Hour)); strings.Contains(day, cityLight) || strings.Contains(day, navy) {
		t.Error("noon over Los Angeles is drawn as night")
	}
	if off := paint(0, midnight); strings.Contains(off, cityLight) || strings.Contains(off, navy) || strings.Contains(layers(), "night") {
		t.Error("night is drawn with the day/night cycle off")
	}
}

// TestNamesToggleFollowsTheView: the Names toggle follows the picture.
// It is off on the globe and on when the focus view opens, where it is
// the names' own switch, the same one as the l key. On the globe the 2
// key leaves it off and the status line says where the names are.
func TestNamesToggleFollowsTheView(t *testing.T) {
	m := interactive()
	m.width, m.height = 130, 40
	press := func(k string) {
		t.Helper()
		next, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
		m = next.(Model)
	}
	if m.namesOn() {
		t.Fatal("Names is on over the globe")
	}
	m.openFocus(effects.FocusEffect{Lat: 39, Lon: -105.5, SpanKm: 900, Label: "Colorado"}, time.Now().Add(-5*time.Second))
	if !m.namesOn() || !strings.Contains(stripStyles(m.View()), "COLORADO") {
		t.Fatal("the focus view opened without its names, or the toggle says off")
	}
	press("2")
	if m.namesOn() || m.closeUp.view.Labels || strings.Contains(stripStyles(m.View()), "COLORADO") {
		t.Error("2 did not hide the focus view's names")
	}
	m.focus = focusGlobe
	press("l")
	if !m.namesOn() {
		t.Error("the toggle does not follow the l key")
	}
	m.leaveFocus()
	if m.namesOn() {
		t.Error("back on the globe, Names is still on")
	}
	press("2")
	if m.namesOn() || !strings.Contains(m.status, "focus view") {
		t.Errorf("2 on the globe: names on %v, status %q", m.namesOn(), m.status)
	}
}

// TestFocusTakesTheKeysFromTheInput: a close view that opens while the
// input is in use takes the keys and puts the input down, so the input
// never looks in use when it is not, and Tab goes round in its order.
func TestFocusTakesTheKeysFromTheInput(t *testing.T) {
	m := interactive()
	tab := func() {
		next, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyTab})
		m = next.(Model)
	}
	tab()
	tab()
	if m.focus != focusInput || !m.input.IsFocused() {
		t.Fatalf("two tabs from the globe: on %q, want the input", m.focus)
	}
	m.openFocus(effects.FocusEffect{Lat: 39, Lon: -105.5, SpanKm: 300, Label: "Colorado"}, time.Now())
	if m.focus != focusGlobe || m.input.IsFocused() {
		t.Fatalf("with the close view open: on %q, input in use %v", m.focus, m.input.IsFocused())
	}
	for _, want := range []string{focusPanel, focusInput, focusGlobe} {
		if tab(); m.focus != want || m.input.IsFocused() != (want == focusInput) {
			t.Errorf("tab: on %q (input in use %v), want %q", m.focus, m.input.IsFocused(), want)
		}
	}
}
