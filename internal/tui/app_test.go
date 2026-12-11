// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// TUI Application: tests
//
// The app driven as a person or a caller outside drives it: keys and
// typed commands go in, and the model, the frame it paints and the
// answers it gives are checked. Most tests take the whole path (parser,
// registry, tool, effect, painter) rather than one function.

package tui

import (
	"context"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/globe"
	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	"github.com/CruzCortes/OLLIN/internal/ui/feed"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/internal/ui/screen/screentest"
	"github.com/CruzCortes/OLLIN/internal/world/census"
	"github.com/CruzCortes/OLLIN/internal/world/dataset"
	"github.com/CruzCortes/OLLIN/internal/world/faults"
	"github.com/CruzCortes/OLLIN/internal/world/relief"
	"github.com/CruzCortes/OLLIN/internal/world/sky"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// TestTabCyclesFocus proves Tab moves focus globe → panel → input → globe.
func TestTabCyclesFocus(t *testing.T) {
	m := New()
	m.width, m.height = 100, 40
	m.ready = true
	m.phase = phaseInteractive
	m.focus = focusGlobe

	tab := tea.KeyMsg{Type: tea.KeyTab}

	step := func(want string) {
		t.Helper()
		next, _ := m.handleInteractive(tab)
		m = next.(Model)
		if m.focus != want {
			t.Fatalf("focus = %q, want %q", m.focus, want)
		}
	}

	step(focusPanel)
	step(focusInput)
	step(focusGlobe)
}

// TestPanIsZoomAware proves one arrow press always travels the same SCREEN
// distance, whatever the zoom. Screen offset is angle*Radius and Radius
// grows with zoom, so without scaling a press at 20x would skip 20x further
// than at 1x.
func TestPanIsZoomAware(t *testing.T) {
	at := func(zoom float64) Model {
		m := New()
		m.width, m.height = 100, 40
		m.globe = globe.NewConfig(100, 40)
		m.ready = true
		m.phase = phaseInteractive
		m.focus = focusGlobe
		m.zoom = zoom
		m.applyZoom()
		return m
	}

	press := func(m Model, k tea.KeyType) Model {
		next, _ := m.handleInteractive(tea.KeyMsg{Type: k})
		return next.(Model)
	}

	var wantYaw, wantPitch float64
	for i, zoom := range []float64{1, 2, 5, 20} {
		m := at(zoom)

		yaw := press(m, tea.KeyLeft).globe.RotationY - m.globe.RotationY
		pitch := press(m, tea.KeyUp).globe.RotationX - m.globe.RotationX
		if yaw <= 0 || pitch <= 0 {
			t.Fatalf("zoom %.0f: no rotation (yaw %.6f, pitch %.6f)", zoom, yaw, pitch)
		}

		// Cells travelled at the centre of view.
		gotYaw, gotPitch := yaw*m.globe.Radius, pitch*m.globe.Radius
		if i == 0 {
			wantYaw, wantPitch = gotYaw, gotPitch
			continue
		}
		if math.Abs(gotYaw-wantYaw) > 1e-9 {
			t.Errorf("zoom %.0f: yaw travel %.4f cells, want %.4f", zoom, gotYaw, wantYaw)
		}
		if math.Abs(gotPitch-wantPitch) > 1e-9 {
			t.Errorf("zoom %.0f: pitch travel %.4f cells, want %.4f", zoom, gotPitch, wantPitch)
		}
	}

	// And the angular step really does shrink — zoomed in gives finer control.
	m1, m20 := at(1), at(20)
	fine := press(m20, tea.KeyLeft).globe.RotationY - m20.globe.RotationY
	coarse := press(m1, tea.KeyLeft).globe.RotationY - m1.globe.RotationY
	if fine >= coarse {
		t.Errorf("step at 20x (%.6f) not finer than at 1x (%.6f)", fine, coarse)
	}
}

// TestPanelSelectionMoves proves up/down moves the selection across the
// Settings + 3 toggles within the panel zone.
func TestPanelSelectionMoves(t *testing.T) {
	m := New()
	m.width, m.height = 100, 40
	m.ready = true
	m.phase = phaseInteractive
	m.focus = focusPanel
	m.panelSel = 0

	down := tea.KeyMsg{Type: tea.KeyDown}
	for want := 1; want <= 3; want++ {
		next, _ := m.handleInteractive(down)
		m = next.(Model)
		if m.panelSel != want {
			t.Fatalf("panelSel = %d, want %d", m.panelSel, want)
		}
	}
	// Wraps back to Settings.
	next, _ := m.handleInteractive(down)
	m = next.(Model)
	if m.panelSel != 0 {
		t.Fatalf("panelSel after wrap = %d, want 0", m.panelSel)
	}
}

// interactive returns a ready model in interactive mode at a common size.
func interactive() Model {
	m := New()
	m.width, m.height = 120, 40
	m.globe = globe.NewConfig(120, 40)
	m.ready = true
	m.phase = phaseInteractive
	m.focus = focusGlobe
	return m
}

// TestWorldCommandSwitchesDayNight drives the real path — typed command,
// parser, registry, tool, effect — and checks the layer ends up in the
// state that was asked for, however often it is asked, and that a bare
// /world opens the list of layers.
func TestWorldCommandSwitchesDayNight(t *testing.T) {
	m := interactive()
	send := func(text string) tea.Cmd {
		t.Helper()
		next, cmd := m.handleSend(text)
		m = next.(Model)
		return cmd
	}

	if m.layers.IsOn(sky.DayNightID) {
		t.Fatal("the day/night cycle is on before any command")
	}

	if cmd := send("/world=dnc,on"); cmd == nil {
		t.Error("switching the layer on scheduled nothing; it would never animate")
	}
	if !m.layers.IsOn(sky.DayNightID) {
		t.Fatal("/world=dnc,on left the layer off")
	}
	if !strings.Contains(m.status, "Day/night cycle ON") {
		t.Errorf("status = %q, want it to name the new state", m.status)
	}

	send("/world=dnc,on") // absolute: still on
	if !m.layers.IsOn(sky.DayNightID) {
		t.Error("a second /world=dnc,on switched the layer off")
	}

	send("/world=dnc") // no state: toggle
	if m.layers.IsOn(sky.DayNightID) {
		t.Error("/world=dnc did not toggle the layer off")
	}

	send("/world=daynight,off")
	if m.layers.IsOn(sky.DayNightID) {
		t.Error("/world=daynight,off left the layer on")
	}

	send("/world")
	if m.panel == nil || m.panel.title != "World Layers" {
		t.Error("bare /world did not open the layer list")
	}
}

// TestDayNightFade: with the layer off its strength is 0 and no lights
// are painted; switching it on eases the strength from 0 to 1 over
// layerFade; and switching it off mid-fade starts from where the fade had
// got to, with no jump.
func TestDayNightFade(t *testing.T) {
	m := interactive()
	now := time.Now()

	if s := m.dncStrength(now); s != 0 {
		t.Fatalf("strength with the layer off = %.2f, want 0", s)
	}
	m.View()
	if lit, _ := m.painter.Lights(); lit != 0 {
		t.Errorf("the layer painted %d lights while off", lit)
	}

	m.setLayer(sky.DayNightID, true, "")
	if s := m.dncStrength(m.dncSince); s != 0 {
		t.Errorf("strength at the instant of switching on = %.2f, want 0", s)
	}
	if s := m.dncStrength(m.dncSince.Add(layerFade / 2)); s <= 0 || s >= 1 {
		t.Errorf("strength halfway through the fade = %.2f, want between 0 and 1", s)
	}
	if s := m.dncStrength(m.dncSince.Add(layerFade)); s != 1 {
		t.Errorf("strength after the fade = %.2f, want 1", s)
	}

	// Switching off mid-fade starts from where the fade had got to.
	m.dncSince = time.Now().Add(-layerFade / 2)
	half := m.dncStrength(time.Now())
	m.setLayer(sky.DayNightID, false, "")
	if s := m.dncStrength(m.dncSince); math.Abs(s-half) > 0.05 {
		t.Errorf("fade-out started at %.2f, want about %.2f (no jump)", s, half)
	}
}

// TestLayerHeartbeat: no beat while no layer is on; a beat once one is; and
// a stale beat is dropped so heartbeats can never pile up.
func TestLayerHeartbeat(t *testing.T) {
	m := interactive()
	if cmd := m.layerBeat(); cmd != nil {
		t.Error("a heartbeat was scheduled with every layer off")
	}

	m.setLayer(sky.DayNightID, true, "")
	if cmd := m.layerBeat(); cmd == nil {
		t.Fatal("no heartbeat with the day/night cycle on")
	}
	live := m.beatSeq

	// A second schedule supersedes the first.
	m.layerBeat()
	if m.beatSeq == live {
		t.Fatal("rescheduling did not advance the heartbeat sequence")
	}
	if _, cmd := m.Update(layerBeatMsg(live)); cmd != nil {
		t.Error("a stale heartbeat was allowed to reschedule itself")
	}
	if _, cmd := m.Update(layerBeatMsg(m.beatSeq)); cmd == nil {
		t.Error("the live heartbeat did not reschedule itself")
	}
}

// TestDayNightFrameKeepsWidth renders a full frame with the layer on and
// checks every line is still exactly the terminal width — the property the
// floating UI depends on.
func TestDayNightFrameKeepsWidth(t *testing.T) {
	m := interactive()
	m.setLayer(sky.DayNightID, true, "")
	m.dncSince = time.Now().Add(-2 * layerFade) // fade finished

	lines := strings.Split(m.View(), "\n")
	if len(lines) != m.height {
		t.Fatalf("frame has %d lines, want %d", len(lines), m.height)
	}
	for i, ln := range lines {
		if w := lipgloss.Width(ln); w != m.width {
			t.Errorf("line %d is %d cells wide, want %d", i, w, m.width)
		}
	}
}

// TestStillViewIsPaintedOnce: while nothing moves, frame after frame reuses
// the picture of the Earth instead of projecting it again; steering the
// globe is what makes a new one.
func TestStillViewIsPaintedOnce(t *testing.T) {
	m := interactive()
	for i := 0; i < 5; i++ {
		m.View()
	}
	if n := m.painter.Builds(); n != 1 {
		t.Errorf("five frames of a still view built the picture %d times, want 1", n)
	}

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	next.(Model).View()
	if n := m.painter.Builds(); n != 2 {
		t.Errorf("after one pan the picture was built %d times, want 2", n)
	}
}

// lockedTerminal lets the screen's writer goroutine and the test share one
// reference terminal.
type lockedTerminal struct {
	mu   sync.Mutex
	term *screentest.Terminal
}

// Write passes the screen's output to the terminal.
func (l *lockedTerminal) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.term.Write(p)
}

// text is what the terminal shows, a line a row.
func (l *lockedTerminal) text() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Join(l.term.Text(), "\n")
}

// TestViewOnOwnScreen runs the model the way the real program does — on
// OLLIN's own screen, Bubble Tea's renderer off — and checks that what the
// terminal ends up showing is exactly the frame the model paints, through
// two pans and two zooms; and that the terminal is given back, with no
// line wrapped and no sequence it does not know.
func TestViewOnOwnScreen(t *testing.T) {
	term := &lockedTerminal{term: screentest.New(120, 40)}
	display := screen.Open(term)
	m := interactive().OnScreen(display)

	show := func(what string) {
		t.Helper()
		if out := m.View(); out != "" {
			t.Fatalf("%s: View returned %d bytes; on its own screen it must return nothing", what, len(out))
		}
		// The same model without a screen says what the frame should be.
		ref := m
		ref.display = nil
		want := stripStyles(ref.View())

		deadline := time.Now().Add(2 * time.Second)
		for term.text() != want {
			if time.Now().After(deadline) {
				t.Fatalf("%s: the terminal does not show the frame the model painted", what)
			}
			time.Sleep(time.Millisecond)
		}
	}

	show("first frame")
	for _, key := range []tea.KeyMsg{
		{Type: tea.KeyLeft}, {Type: tea.KeyUp},
		{Type: tea.KeyRunes, Runes: []rune{'q'}}, {Type: tea.KeyRunes, Runes: []rune{'q'}},
	} {
		next, _ := m.Update(key)
		m = next.(Model)
		show("after " + key.String())
	}

	display.Close()
	term.mu.Lock()
	defer term.mu.Unlock()
	if term.term.Modes[1049] || !term.term.Modes[25] {
		t.Errorf("after Close: alt screen %v, cursor shown %v", term.term.Modes[1049], term.term.Modes[25])
	}
	if term.term.Wrapped != 0 || len(term.term.Unknown) != 0 {
		t.Errorf("output wrapped %d times; unknown sequences %q", term.term.Wrapped, term.term.Unknown)
	}
}

// stripStyles removes SGR sequences, leaving the text of a frame.
func stripStyles(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b {
			for i < len(s) && s[i] != 'm' {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// TestSlashShortcut pins the "/" shortcut: from the globe it jumps to the
// input with the slash already typed; it is one-way (a second "/" is just a
// character); it does nothing from the panel, behind the help panel or on
// the title screen; and it never disturbs a draft that is already in the
// input.
func TestSlashShortcut(t *testing.T) {
	slash := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}
	press := func(m Model, k tea.KeyMsg) Model {
		next, _ := m.handleInteractive(k)
		return next.(Model)
	}

	// From the globe: focus moves to the input and "/" is typed.
	m := press(interactive(), slash)
	if m.focus != focusInput || !m.input.IsFocused() {
		t.Fatalf("after / from the globe: focus = %q, input focused = %v", m.focus, m.input.IsFocused())
	}
	if got := m.input.GetValue(); got != "/" {
		t.Fatalf("input = %q, want \"/\"", got)
	}

	// Again, now inside the input: it is only a character, not a way back.
	m = press(m, slash)
	if m.focus != focusInput || m.input.GetValue() != "//" {
		t.Errorf("second /: focus = %q, input = %q; want input, \"//\"", m.focus, m.input.GetValue())
	}

	// Tab leaves, as it does when you Tab in.
	m = press(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.focus != focusGlobe || m.input.IsFocused() {
		t.Errorf("Tab from the input: focus = %q, input focused = %v", m.focus, m.input.IsFocused())
	}

	// Back on the globe with a draft waiting: / returns to it untouched.
	m = press(m, slash)
	if m.focus != focusInput || m.input.GetValue() != "//" {
		t.Errorf("/ with a draft: focus = %q, input = %q; want input, draft unchanged", m.focus, m.input.GetValue())
	}

	// From the panel: nothing happens.
	p := interactive()
	p.focus = focusPanel
	p = press(p, slash)
	if p.focus != focusPanel || p.input.GetValue() != "" {
		t.Errorf("/ from the panel: focus = %q, input = %q; want no change", p.focus, p.input.GetValue())
	}

	// Behind the modal help panel: nothing happens.
	h := interactive()
	h.panel = &textPanel{title: "OLLIN Help", lines: []string{"x"}}
	h = press(h, slash)
	if h.focus != focusGlobe || h.input.GetValue() != "" || h.panel == nil {
		t.Errorf("/ behind the help panel: focus = %q, input = %q", h.focus, h.input.GetValue())
	}

	// On the splash: / is not a shortcut (the globe is not interactive yet).
	s := New()
	s.width, s.height, s.ready = 120, 40, true
	next, _ := s.handleKey(slash)
	if s = next.(Model); s.phase != phaseSplash || s.focus != focusGlobe || s.input.GetValue() != "" {
		t.Errorf("/ on the splash changed state: phase %v focus %q input %q", s.phase, s.focus, s.input.GetValue())
	}
}

// TestTwinkleHoldsWhileSteering: the lights' clock stands still from the
// moment the view moves until steerHold after, then carries on from the
// same reading — so steering frames carry no twinkle and nothing jumps
// when the twinkle resumes.
func TestTwinkleHoldsWhileSteering(t *testing.T) {
	m := interactive()
	m.started = time.Now().Add(-10 * time.Second)

	before := m.twinkleClock(time.Now())
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = next.(Model)
	if m.steeredAt.IsZero() {
		t.Fatal("a pan was not noticed as steering")
	}

	held := m.twinkleClock(m.steeredAt.Add(steerHold / 2))
	if held != m.heldAt || math.Abs(held-before) > 0.05 {
		t.Errorf("clock during the hold = %.3f, want it frozen at %.3f", held, before)
	}
	resumed := m.twinkleClock(m.steeredAt.Add(steerHold + time.Second))
	if math.Abs(resumed-(held+1)) > 1e-6 {
		t.Errorf("clock one second after the hold = %.3f, want %.3f (carrying on, no jump)", resumed, held+1)
	}

	// A key that does not move the view does not hold the clock.
	still := interactive()
	next, _ = still.Update(tea.KeyMsg{Type: tea.KeyTab})
	if !next.(Model).steeredAt.IsZero() {
		t.Error("a key that did not move the view froze the twinkle")
	}
}

// TestHighlightLastsUntilSteered drives /tp ... -highlight end to end: the
// place is marked through the whole flight and after it, and the first
// pan, zoom or teleport somewhere else takes the mark away.
func TestHighlightLastsUntilSteered(t *testing.T) {
	m := interactive()
	step := func(msg tea.Msg) {
		t.Helper()
		next, _ := m.Update(msg)
		m = next.(Model)
	}
	send := func(text string) {
		t.Helper()
		next, _ := m.handleSend(text)
		m = next.(Model)
	}

	send("/tp=usa,indiana")
	if m.mark != nil {
		t.Fatal("a plain /tp marked the place")
	}

	send("/tp=usa,indiana -highlight")
	if m.mark == nil || m.mark.Name != "Indiana" {
		t.Fatalf("mark = %v, want Indiana", m.mark)
	}
	if m.anim == nil || m.anim.toZoom != maxZoom {
		t.Fatalf("flight = %+v, want one ending at full zoom", m.anim)
	}
	for i := 0; i < teleportFrames+2; i++ {
		step(frameMsg(time.Now()))
	}
	if m.anim != nil {
		t.Fatal("the flight never ended")
	}
	if m.mark == nil {
		t.Fatal("the mark was lost during the flight")
	}
	if m.zoom != maxZoom {
		t.Errorf("zoom on arrival = %.2f, want %.1f", m.zoom, maxZoom)
	}

	white := lipgloss.NewStyle().Foreground(lipgloss.Color(markColor)).Render("▪")
	if !strings.Contains(m.View(), white) {
		t.Error("no white outline on screen after arriving")
	}

	step(tea.KeyMsg{Type: tea.KeyTab}) // not steering
	step(tea.KeyMsg{Type: tea.KeyTab})
	step(tea.KeyMsg{Type: tea.KeyTab})
	if m.mark == nil {
		t.Fatal("a key that does not move the globe took the mark away")
	}
	step(tea.KeyMsg{Type: tea.KeyLeft})
	if m.mark != nil {
		t.Error("the mark outlived a pan")
	}

	send("/tp=usa,indiana -highlight")
	step(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if m.mark != nil {
		t.Error("the mark outlived a zoom")
	}

	send("/tp=usa,indiana -highlight")
	send("/tp=mexico")
	if m.mark != nil {
		t.Error("the mark outlived a teleport somewhere else")
	}
}

// TestDestructionEndToEnd drives /destruction through the real path:
// typed command, parser, registry, tool, effects, the world's ruin.
func TestDestructionEndToEnd(t *testing.T) {
	m := interactive()
	send := func(text string) tea.Cmd {
		t.Helper()
		next, cmd := m.handleSend(text)
		m = next.(Model)
		return cmd
	}

	// Here: no flight, starts at once, at the centre of the view.
	before := m.globe
	if cmd := send("/destruction=quake,here -mag=8"); cmd == nil {
		t.Error("an earthquake scheduled nothing; it would never animate")
	}
	if m.anim != nil || m.globe != before {
		t.Error("an earthquake here moved the view")
	}
	if m.ruin.Scars() != 1 || !m.ruin.Busy(time.Now()) {
		t.Fatalf("scars = %d, busy = %v; want one earthquake under way", m.ruin.Scars(), m.ruin.Busy(time.Now()))
	}
	if !strings.Contains(m.status, "M8.0 earthquake") {
		t.Errorf("status = %q", m.status)
	}
	lat, lon := globe.CenterCoord(m.globe)
	if out := m.ruin.Outage(time.Now().Add(time.Minute)); out == nil || out(lat, lon) < 0.9 {
		t.Error("the place being looked at was not ruined")
	}
	if m.layerBeat() == nil {
		t.Error("no heartbeat while an earthquake is playing")
	}

	// Somewhere else: fly there first; the ground waits for the arrival.
	send("/destruction=quake,mexico,oaxaca -mag=7.5")
	if m.anim == nil {
		t.Fatal("no flight to the earthquake")
	}
	if m.ruin.Scars() != 2 {
		t.Fatalf("scars = %d, want 2", m.ruin.Scars())
	}
	arrival := time.Now().Add(time.Duration(teleportFrames-1) * frameInterval)
	oaxaca := m.ruin.Outage(arrival.Add(-200 * time.Millisecond))
	if oaxaca != nil && oaxaca(17.0, -96.7) > 0 {
		t.Error("Oaxaca was ruined before the globe got there")
	}

	// Bad input is reported, never fatal, and changes nothing.
	send("/destruction=quake,atlantis")
	send("/destruction=meteor")
	if m.ruin.Scars() != 2 {
		t.Errorf("scars = %d after two mistakes, want still 2", m.ruin.Scars())
	}

	send("/destruction=reset")
	if m.ruin.Scars() != 0 || m.ruin.Busy(time.Now()) {
		t.Error("reset left ruin behind")
	}
}

// TestTsunamiEndToEnd: an earthquake off Japan says it raised a wave,
// keeps the world busy while the wave crosses, shows its clock, and costs
// more lives as it reaches far coasts. One far inland or too small raises
// none, and reset stills the sea.
func TestTsunamiEndToEnd(t *testing.T) {
	m := interactive()
	send := func(text string) {
		t.Helper()
		next, _ := m.handleSend(text)
		m = next.(Model)
	}

	send("/destruction=quake,38.3,142.4 -mag=9")
	if !strings.Contains(m.status, "tsunami: crossing the ocean") {
		t.Errorf("status = %q", m.status)
	}
	if len(m.ruin.Waves()) != 1 {
		t.Fatalf("%d waves, want 1", len(m.ruin.Waves()))
	}
	wave := m.ruin.Waves()[0]
	mid := wave.Start.Add(8 * time.Second)
	if !m.ruin.Busy(mid) {
		t.Error("nothing keeps the screen moving while the wave crosses")
	}
	labels, figures := m.tollLines(mid)
	if n := len(labels); n == 0 || labels[n-1] != "TSUNAMI" || !strings.Contains(figures[n-1], "T+8.0 H") {
		t.Errorf("readout = %q %q, want a TSUNAMI clock at T+8.0 H", labels, figures)
	}
	if early, late := m.peopleLost(wave.Start.Add(5*time.Second)), m.peopleLost(wave.Start.Add(30*time.Second)); late.Dead <= early.Dead {
		t.Errorf("lost %d five hours in and %d after thirty; far coasts cost nothing", early.Dead, late.Dead)
	}

	send("/destruction=quake,38.5,-98 -mag=9") // Kansas
	if !strings.Contains(m.status, "no tsunami: too far inland") {
		t.Errorf("status = %q", m.status)
	}
	send("/destruction=quake,38.3,142.4 -mag=6")
	if strings.Contains(m.status, "tsunami") {
		t.Errorf("a small earthquake mentions a tsunami: %q", m.status)
	}

	send("/destruction=reset")
	if len(m.ruin.Waves()) != 0 || m.ruin.Touched() {
		t.Error("reset left the sea moving")
	}
}

// TestFaultsEndToEnd: /world=faults switches the layer by any of its
// names and draws it; -main and -others each leave one kind of line;
// /world=off switches every layer off; and an earthquake says which fault
// it broke and shows a seismograph, or names none far from any fault.
func TestFaultsEndToEnd(t *testing.T) {
	m := interactive()
	send := func(text string) {
		t.Helper()
		next, _ := m.handleSend(text)
		m = next.(Model)
	}

	send("/world=faults,on")
	if !m.layers.IsOn(faults.ID) || !strings.Contains(m.status, "Fault lines ON") {
		t.Fatalf("status = %q, layer on = %v", m.status, m.layers.IsOn(faults.ID))
	}
	send("/world=fault,off")
	if m.layers.IsOn(faults.ID) {
		t.Error("/world=fault,off left the layer on")
	}
	send("/world=flt")
	if !m.layers.IsOn(faults.ID) {
		t.Error("/world=flt did not toggle the layer on")
	}
	red := lipgloss.NewStyle().Foreground(lipgloss.Color(faults.Palette()[faults.ToneMajor])).Render("─")
	if !strings.Contains(m.View(), red) {
		t.Error("no plate boundary on screen with the layer on")
	}

	// One kind of line at a time, then everything off at once.
	yellow := lipgloss.NewStyle().Foreground(lipgloss.Color(faults.Palette()[faults.ToneOther])).Render("─")
	send("/tp=usa,california")
	for m.anim != nil {
		m.stepTeleport(time.Now())
	}
	send("/world=faults,on -others")
	if v := m.View(); strings.Contains(v, red) || !strings.Contains(v, yellow) {
		t.Errorf("-others: red on screen %v, yellow %v", strings.Contains(v, red), strings.Contains(v, yellow))
	}
	send("/world=faults -main")
	if v := m.View(); !m.layers.IsOn(faults.ID) || strings.Contains(v, yellow) {
		t.Error("-main: the layer went off, or the other faults are still drawn")
	}
	if !strings.Contains(m.status, "plate boundaries only") {
		t.Errorf("status = %q", m.status)
	}
	send("/world=dnc,on")
	send("/world=off")
	if m.layers.IsOn(faults.ID) || m.layers.IsOn(sky.DayNightID) || m.status != "Layers off: Day/night cycle, Fault lines" {
		t.Errorf("after /world=off: status %q, faults %v, dnc %v", m.status, m.layers.IsOn(faults.ID), m.layers.IsOn(sky.DayNightID))
	}
	send("/world=faults,on")
	if m.layers.Variant(faults.ID) != "" {
		t.Error("switching the layer on with no flag kept the last filter")
	}

	send("/destruction=quake,38.3,142.4 -mag=9")
	if !strings.Contains(m.status, "on the OKHOTSK / PACIFIC subduction zone") {
		t.Errorf("status = %q", m.status)
	}
	labels, figures := m.tollLines(m.ruin.Epicentres()[0].Start.Add(time.Second))
	found := false
	for i, l := range labels {
		if l == "SEISMOGRAPH M9.0" && strings.ContainsAny(figures[i], "▅▆▇█") {
			found = true
		}
	}
	if !found {
		t.Errorf("no seismograph in the readout: %q %q", labels, figures)
	}

	send("/destruction=quake,38.5,-98 -mag=5") // Kansas: no fault near
	if strings.Contains(m.status, "on the") || strings.Contains(m.status, "on a ") {
		t.Errorf("an earthquake far from any fault names one: %q", m.status)
	}
}

// TestRemoteCommands: a command from outside takes the same path as a
// typed one and is answered; what a tool would open in a panel goes to
// the caller instead, and asking a question changes nothing on screen.
func TestRemoteCommands(t *testing.T) {
	m := interactive()
	ask := func(text string) (string, tea.Cmd) {
		t.Helper()
		reply := make(chan string, 1)
		next, cmd := m.handleRemote(RemoteMsg{Text: text, Reply: reply})
		m = next.(Model)
		select {
		case r := <-reply:
			return r, cmd
		default:
			t.Fatalf("%q was not answered", text)
			return "", nil
		}
	}

	reply, cmd := ask("/look")
	if !strings.Contains(reply, "view:") || !strings.Contains(reply, "layers:   on: none") {
		t.Errorf("/look -> %q", reply)
	}
	if m.panel != nil || m.status != "" || cmd != nil {
		t.Error("a question from outside changed the screen")
	}

	reply, cmd = ask("/world=faults,on -main")
	if reply != "Fault lines ON — plate boundaries only\n" || !m.layers.IsOn(faults.ID) || cmd == nil {
		t.Errorf("/world=faults,on -main -> %q, on %v", reply, m.layers.IsOn(faults.ID))
	}
	if m.status == "" {
		t.Error("an action from outside is not shown on the status line")
	}

	reply, _ = ask("/destruction=quake,38.3,142.4 -mag=9")
	if !strings.Contains(reply, "OKHOTSK / PACIFIC") || !strings.Contains(reply, "tsunami") {
		t.Errorf("quake -> %q", reply)
	}
	reply, _ = ask("/look")
	for _, want := range []string{"faults -main", "quakes:   1 on the map", "M9.0 at 38.30, 142.40", "tsunami from", "/destruction=reset"} {
		if !strings.Contains(reply, want) {
			t.Errorf("/look lacks %q:\n%s", want, reply)
		}
	}

	if reply, _ = ask("/help-tools"); !strings.Contains(reply, "/look") || m.panel != nil {
		t.Errorf("/help-tools from outside: panel open %v, mentions /look %v", m.panel != nil, strings.Contains(reply, "/look"))
	}
	for text, want := range map[string]string{
		"hello":         "not a command",
		"/nope":         "unknown command: /nope",
		"/world=nope":   "unknown layer: nope",
		"/tp=atlantis":  "atlantis",
		"/look=closely": "usage: /look",
	} {
		if reply, _ := ask(text); !strings.Contains(reply, want) {
			t.Errorf("%q -> %q, want %q", text, reply, want)
		}
	}

	// From the title screen, asking leaves it up; acting goes to the globe.
	title := New()
	title.width, title.height, title.ready = 120, 40, true
	title.globe = globe.NewConfig(120, 40)
	reply2 := make(chan string, 2)
	next0, _ := title.handleRemote(RemoteMsg{Text: "/look", Reply: reply2})
	if title = next0.(Model); title.phase != phaseSplash || !strings.Contains(<-reply2, "title screen") {
		t.Error("/look from outside took the title screen away, or did not mention it")
	}
	next0, _ = title.handleRemote(RemoteMsg{Text: "/tp=japan", Reply: reply2})
	if title = next0.(Model); title.phase != phaseInteractive || title.anim == nil {
		t.Error("/tp from outside did not leave the title screen and start flying")
	}

	// A person typing /look gets the panel.
	next, _ := m.handleSend("/look")
	if m = next.(Model); m.panel == nil || m.panel.title != "What OLLIN Is Showing" {
		t.Error("typing /look did not open the report")
	}
}

// TestQuakeSequence: a list of earthquakes given at once, each to start
// after its own wait, plays in order without the view moving, and the
// population readout can be hidden while the map stands for real events.
func TestQuakeSequence(t *testing.T) {
	m := interactive()
	send := func(text string) {
		t.Helper()
		next, _ := m.handleSend(text)
		m = next.(Model)
	}

	send("/tp=usa,alaska")
	for m.anim != nil {
		m.stepTeleport(time.Now())
	}
	view := m.globe
	began := time.Now()
	send("/destruction=quake,59.2,-152.5 -mag=5.2 -stay")
	send("/destruction=quake,61.4,-150.1 -mag=4.8 -after=3")
	send("/destruction=quake,62.4,-148.3 -mag=4.6 -after=6")
	if m.anim != nil || m.globe != view {
		t.Error("an earthquake that was to stay moved the view")
	}
	if !strings.HasSuffix(m.status, "in 6 s") && !strings.Contains(m.status, "in 6 s   ") {
		t.Errorf("status = %q, want it to say when", m.status)
	}

	marks := m.ruin.Epicentres()
	if len(marks) != 3 {
		t.Fatalf("%d earthquakes, want 3", len(marks))
	}
	for i, wait := range []time.Duration{0, 3 * time.Second, 6 * time.Second} {
		if off := marks[i].Start.Sub(began) - wait; off < -50*time.Millisecond || off > time.Second {
			t.Errorf("earthquake %d starts %v after it was asked for, want %v", i+1, marks[i].Start.Sub(began), wait)
		}
	}
	// The first is still playing though later ones were added after it,
	// and the screen keeps moving until the last has played.
	if !m.ruin.Trembling(began.Add(500 * time.Millisecond)) {
		t.Error("adding later earthquakes cut the first one short")
	}
	if !m.ruin.Busy(began.Add(5*time.Second)) || m.layerBeat() == nil {
		t.Error("nothing keeps the screen moving while earthquakes are still to come")
	}

	// The readout: on by default, hidden on request, and it stays hidden
	// across a reset; the seismograph is not part of it.
	at := began.Add(6500 * time.Millisecond)
	if labels, _ := m.tollLines(at); len(labels) == 0 || labels[0] != "WORLD POPULATION" {
		t.Fatalf("readout = %q", labels)
	}
	send("/destruction=readout,off")
	labels, _ := m.tollLines(at)
	if len(labels) != 1 || !strings.HasPrefix(labels[0], "SEISMOGRAPH") {
		t.Errorf("hidden readout = %q, want only the seismograph", labels)
	}
	if strings.Contains(stripStyles(m.View()), "WORLD POPULATION") {
		t.Error("the population is on screen with the readout off")
	}
	m.eyes.Set(m.sight(at))
	if res, _ := mustTool(t, m, "look").Execute(context.Background(), nil); !strings.Contains(panelText(res), "readout hidden") {
		t.Errorf("/look does not say the readout is hidden")
	}
	send("/destruction=reset")
	send("/destruction=quake -mag=6")
	if labels, _ := m.tollLines(time.Now().Add(time.Minute)); len(labels) != 0 {
		t.Errorf("the readout came back after a reset: %q", labels)
	}
	send("/destruction=readout,on")
	if labels, _ := m.tollLines(time.Now().Add(time.Minute)); len(labels) != 3 {
		t.Errorf("readout on = %q", labels)
	}
}

// TestTalkArea: what is said from outside is typed out above the input,
// what is run from outside is listed there, and the row just above the
// input stays the status line's own.
func TestTalkArea(t *testing.T) {
	m := interactive()
	remote := func(line string) string {
		t.Helper()
		reply := make(chan string, 1)
		next, _ := m.handleRemote(RemoteMsg{Text: line, Reply: reply})
		m = next.(Model)
		return <-reply
	}
	if got := remote(RemoteIdle); got != "idle\n" {
		t.Fatalf("at rest, %s -> %q", RemoteIdle, got)
	}

	// Commas, dashes and flags in what is said are text, not arguments.
	remote(`/say=# Oaxaca, Mexico\nM7.5 - shallow, on the coast -mag=7 is **not** a flag.`)
	if got := remote(RemoteIdle); got != "busy\n" {
		t.Errorf("while a message is being typed, %s -> %q", RemoteIdle, got)
	}
	if m.status != "" {
		t.Errorf("saying something wrote on the status line: %q", m.status)
	}
	remote("/world=faults,on")
	remote("/nonsense")
	remote("/look") // a question: not listed

	typed := time.Now().Add(time.Minute)
	lines := strings.Split(stripStyles(m.feed.Render(inputMaxWidth, typed)), "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	want := []string{
		"Oaxaca, Mexico",
		"M7.5 - shallow, on the coast -mag=7 is not a flag.",
		"",
		"● Ran /world=faults,on",
		"● Failed /nonsense",
	}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Fatalf("talk area:\n got %q\nwant %q", lines, want)
	}

	// On screen: above the status row, which holds the command's own
	// answer, which in turn is above the input.
	screen := strings.Split(stripStyles(m.View()), "\n")
	row := func(text string) int {
		for y, line := range screen {
			if strings.Contains(line, text) {
				return y
			}
		}
		return -1
	}
	input, status, said := row("Type a message"), row("Fault lines ON"), row("● Ran /world=faults,on")
	if input < 0 || status < 0 || said < 0 {
		t.Fatalf("input row %d, status row %d, talk row %d: one is not on screen", input, status, said)
	}
	if said >= status || status >= input {
		t.Errorf("talk row %d, status row %d, input row %d: want them in that order", said, status, input)
	}

	// A typed /say works the same, and a bare one clears.
	next, _ := m.handleSend("/say=typed by hand")
	m = next.(Model)
	if !strings.Contains(stripStyles(m.feed.Render(60, typed.Add(time.Minute))), "typed by hand") {
		t.Error("a typed /say is not in the talk area")
	}
	remote("/say")
	if !m.feed.Empty() {
		t.Error("bare /say did not clear the talk area")
	}
}

// TestIdleWaitsForWhatWasStarted: the question `ollin play` asks between
// two commands is answered "busy" while a flight or an earthquake that a
// command started is still going.
func TestIdleWaitsForWhatWasStarted(t *testing.T) {
	m := interactive()
	ask := func(line string) string {
		reply := make(chan string, 1)
		next, _ := m.handleRemote(RemoteMsg{Text: line, Reply: reply})
		m = next.(Model)
		return <-reply
	}
	ask("/tp=mexico")
	if got := ask(RemoteIdle); got != "busy\n" {
		t.Errorf("in flight: %q", got)
	}
	for m.anim != nil {
		m.stepTeleport(time.Now())
	}
	if got := ask(RemoteIdle); got != "idle\n" {
		t.Errorf("landed: %q", got)
	}
	ask("/destruction=quake -mag=5")
	if got := ask(RemoteIdle); got != "busy\n" {
		t.Errorf("ground moving: %q", got)
	}
	if m.busy(time.Now().Add(10 * time.Minute)) {
		t.Error("still busy long after everything has finished")
	}
}

// TestChartOnScreen: a chart sent from outside takes the ten rows above
// the status row, is answered in words, and holds a play until it has
// been drawn and looked at.
func TestChartOnScreen(t *testing.T) {
	m := interactive()
	ask := func(line string) string {
		reply := make(chan string, 1)
		next, _ := m.handleRemote(RemoteMsg{Text: line, Reply: reply})
		m = next.(Model)
		return <-reply
	}
	if got := ask("/chart=pie 1 2"); !strings.Contains(got, "unknown kind") || !m.feed.Empty() {
		t.Errorf("a bad chart -> %q, and the talk area is touched: %v", got, !m.feed.Empty())
	}
	got := ask("/chart=bars Mon:3, Tue:9, Wed:5 -title=Quakes, by day -mark=max -anim=none")
	if got != "Chart: bars, 3 values\n" {
		t.Errorf("reply %q", got)
	}
	if ask(RemoteIdle) != "busy\n" {
		t.Error("a play does not wait for a chart to be looked at")
	}

	screen := strings.Split(stripStyles(m.View()), "\n")
	top, input := -1, -1
	for y, line := range screen {
		if strings.Contains(line, "Quakes, by day") {
			top = y
		}
		if strings.Contains(line, "Type a message") {
			input = y
		}
	}
	// Ten rows of chart, a row of air, the status row, the input's
	// border, the input.
	if top < 0 || input-top != feed.MaxLines+3 {
		t.Fatalf("the chart's heading is on row %d and the input on row %d", top, input)
	}
	if !strings.Contains(screen[top], "Tue 9") || !strings.Contains(screen[top+feed.MaxLines-1], "Mon") {
		t.Errorf("heading %q, axis %q", screen[top], screen[top+feed.MaxLines-1])
	}
	if strings.Contains(strings.Join(screen, "\n"), "● Ran /chart") {
		t.Error("the chart is listed as a command over itself")
	}
}

// TestRemoteDataIsListed: a data set shown from outside is listed in
// the talk area like any other command that does something.
func TestRemoteDataIsListed(t *testing.T) {
	m := interactive()
	dir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	reply := make(chan string, 1)
	next, _ := m.handleRemote(RemoteMsg{Text: "/data=" + dir + "/states.json", Reply: reply})
	m = next.(Model)
	if got := <-reply; !strings.Contains(got, "Data:") || m.feed.Empty() {
		t.Errorf("reply %q, talk area empty: %v", got, m.feed.Empty())
	}
}

// TestInputWidth: half the terminal, within its limits, and never wider
// than a narrow terminal has room for.
func TestInputWidth(t *testing.T) {
	for terminal, want := range map[int]int{400: inputMaxWidth, 144: inputMaxWidth, 100: 50, 60: inputMinWidth, 30: 26} {
		if got := inputWidth(terminal); got != want {
			t.Errorf("inputWidth(%d) = %d, want %d", terminal, got, want)
		}
	}
}

// mustTool is a registered tool, by name.
func mustTool(t *testing.T, m Model, name string) core.Tool {
	t.Helper()
	tool, ok := m.registry.Get(name)
	if !ok {
		t.Fatalf("no /%s", name)
	}
	return tool
}

// panelText is the text of the panel a result asks to open, or "".
func panelText(res core.Result) string {
	for _, e := range res.Effects {
		if p, ok := e.(effects.ShowTextEffect); ok {
			return strings.Join(p.Lines, "\n")
		}
	}
	return ""
}

// TestNukeCameraFollowsTheMissile drives /destruction=nuke end to end:
// the camera leaves with the missile, pulls back half way and is over the
// target when it lands, which is when the target is ruined. With -from it
// flies to the launch site first; a key press calls the camera off but
// not the missile; and a strike on the spot moves nothing.
func TestNukeCameraFollowsTheMissile(t *testing.T) {
	m := interactive()
	send := func(text string) {
		t.Helper()
		next, _ := m.handleSend(text)
		m = next.(Model)
	}
	centre := func() (float64, float64) { return globe.CenterCoord(m.globe) }

	// From here: one clocked flight, starting after the countdown.
	startLat, startLon := centre()
	send("/destruction=nuke,france -size=big")
	if m.anim == nil || m.anim.dur <= 0 || m.animNext != nil {
		t.Fatalf("anim = %+v, next = %+v; want one clocked flight", m.anim, m.animNext)
	}
	if m.ruin.Scars() != 1 || !m.ruin.Busy(time.Now()) {
		t.Fatal("no strike under way")
	}
	launch, flight := m.anim.start, m.anim.dur

	m.stepTeleport(launch.Add(-50 * time.Millisecond))
	if lat, lon := centre(); math.Abs(lat-startLat) > 1e-9 || math.Abs(lon-startLon) > 1e-9 {
		t.Error("the camera left before the missile did")
	}
	m.stepTeleport(launch.Add(flight / 2))
	if m.zoom >= m.anim.toZoom {
		t.Errorf("zoom half way = %.2f, want it pulled back from the %.2f it ends at", m.zoom, m.anim.toZoom)
	}
	m.stepTeleport(launch.Add(flight))
	if m.anim != nil {
		t.Fatal("the camera is still travelling after the missile has landed")
	}
	if lat, lon := centre(); math.Abs(lat-46.2) > 1.5 || math.Abs(lon-2.2) > 1.5 {
		t.Errorf("camera ended at %.1f, %.1f; want France", lat, lon)
	}
	if out := m.ruin.Outage(launch.Add(flight + time.Minute)); out == nil || out(46.2, 2.2) < 0.9 {
		t.Error("France was not ruined")
	}
	if out := m.ruin.Outage(launch.Add(flight / 2)); out != nil && out(46.2, 2.2) > 0 {
		t.Error("France was ruined while the missile was in the air")
	}

	// From somewhere else: fly to the launch site first, then follow.
	send("/destruction=reset")
	send("/destruction=nuke,france -from=usa.arizona -size=huge")
	if m.anim == nil || m.anim.dur != 0 || m.animNext == nil {
		t.Fatalf("anim = %+v, next = %+v; want a plain flight with the chase planned after it", m.anim, m.animNext)
	}
	chase := *m.animNext
	for i := 0; i < teleportFrames; i++ {
		m.stepTeleport(time.Now())
	}
	if lat, lon := centre(); math.Abs(lat-34.3) > 1.5 || math.Abs(lon+111.7) > 1.5 {
		t.Errorf("camera at %.1f, %.1f before launch; want Arizona", lat, lon)
	}
	if m.anim == nil || m.anim.dur != chase.dur || m.animNext != nil {
		t.Fatalf("the chase did not begin when the first flight ended: %+v", m.anim)
	}
	m.stepTeleport(chase.start.Add(chase.dur))
	if lat, lon := centre(); m.anim != nil || math.Abs(lat-46.2) > 1.5 || math.Abs(lon-2.2) > 1.5 {
		t.Errorf("camera ended at %.1f, %.1f (anim %v); want France", lat, lon, m.anim != nil)
	}

	// Grabbing the globe cancels the whole plan; the missile flies on.
	send("/destruction=nuke,france -from=usa.arizona")
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = next.(Model)
	if m.anim != nil || m.animNext != nil {
		t.Error("a key press did not hand the globe back")
	}
	if !m.ruin.Busy(time.Now()) {
		t.Error("cancelling the camera cancelled the missile")
	}

	// From here to here: nothing to follow, it just goes off.
	send("/destruction=reset")
	send("/destruction=nuke")
	if m.anim != nil || m.ruin.Scars() != 1 {
		t.Errorf("anim = %v, scars = %d; want an explosion on the spot and a still camera", m.anim != nil, m.ruin.Scars())
	}
}

// TestPeopleCountRunsAndResets: the readout appears with the first scar,
// its numbers run while the scar spreads and hold once it has settled,
// they add up, and reset takes the readout away.
func TestPeopleCountRunsAndResets(t *testing.T) {
	m := interactive()
	if strings.Contains(stripStyles(m.View()), "WORLD POPULATION") {
		t.Fatal("the readout shows in an untouched world")
	}
	if (m.peopleLost(time.Now()) != census.Toll{}) {
		t.Fatal("people lost in an untouched world")
	}

	// A big one on Paris, landed and counted at chosen instants.
	now := time.Now()
	k := m.ruin.AddStrike(48.86, 2.35, 48.86, 2.35, 200, now, 0)
	early := m.peopleLost(k.Detonation().Add(300 * time.Millisecond))
	settled := m.peopleLost(k.Detonation().Add(time.Minute))
	if early.Dead == 0 || early.Dead >= settled.Dead {
		t.Errorf("lost early = %d, settled = %d; want the count to run up", early.Dead, settled.Dead)
	}
	if settled.Dead < 1e6 || settled.Dead > settled.Affected {
		t.Errorf("settled toll = %+v; want millions lost around Paris, never more than live there", settled)
	}
	if again := m.peopleLost(k.Detonation().Add(2 * time.Minute)); again != settled {
		t.Errorf("the count moved after the scar had settled: %+v then %+v", settled, again)
	}

	// A second strike on the same spot cannot kill the same people twice.
	m.ruin.AddStrike(48.86, 2.35, 48.86, 2.35, 200, now, 0)
	both := m.peopleLost(k.Detonation().Add(time.Minute))
	if both.Affected != settled.Affected || both.Dead <= settled.Dead || both.Dead > both.Affected {
		t.Errorf("one strike %+v, two on the same spot %+v", settled, both)
	}

	labels, figures := m.tollLines(k.Detonation().Add(time.Minute))
	if len(labels) != 3 || len(figures) != 3 {
		t.Fatalf("readout = %v / %v", labels, figures)
	}
	if want := grouped(m.census.World() - both.Dead); strings.TrimSpace(figures[0]) != want {
		t.Errorf("world population shown = %q, want %q", figures[0], want)
	}
	if len(figures[0]) != len(figures[1]) || len(figures[1]) != len(figures[2]) {
		t.Errorf("figures are not aligned: %q", figures)
	}
	view := stripStyles(m.View())
	for _, want := range []string{"WORLD POPULATION", "IN THE RUINS", "LOST (ESTIMATED)"} {
		if !strings.Contains(view, want) {
			t.Errorf("the screen does not show %q", want)
		}
	}

	next, _ := m.handleSend("/destruction=reset")
	m = next.(Model)
	if strings.Contains(stripStyles(m.View()), "WORLD POPULATION") {
		t.Error("the readout outlived a reset")
	}
	if (m.peopleLost(time.Now()) != census.Toll{}) {
		t.Error("people still lost after a reset")
	}
}

// TestGrouped: a comma every three digits, below zero as well.
func TestGrouped(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 7654092021: "7,654,092,021", -86: "-86", -1234: "-1,234"} {
		if got := grouped(n); got != want {
			t.Errorf("grouped(%d) = %q, want %q", n, got, want)
		}
	}
}

// TestElevationEndToEnd: /world=elevation fills the land with marks for
// its height, in the layer's own colours, and takes them away again.
func TestElevationEndToEnd(t *testing.T) {
	m := interactive()
	send := func(text string) {
		t.Helper()
		next, _ := m.handleSend(text)
		m = next.(Model)
		for m.anim != nil {
			m.stepTeleport(time.Now())
		}
	}
	white := lipgloss.NewStyle().Foreground(lipgloss.Color(relief.Palette()[relief.ToneHighest-1]))
	peak, crest := white.Render("▲"), white.Render("^")
	high := func() bool { v := m.View(); return strings.Contains(v, peak) || strings.Contains(v, crest) }

	send("/tp=nepal")
	if high() {
		t.Fatal("high ground is drawn with the layer off")
	}
	send("/world=terrain,on")
	if !m.layers.IsOn(relief.ID) || !strings.Contains(m.status, "Elevation ON") {
		t.Fatalf("status = %q, layer on = %v", m.status, m.layers.IsOn(relief.ID))
	}
	if !high() {
		t.Error("no high ground over the Himalaya with the layer on")
	}
	plain := stripStyles(m.View())
	if !strings.Contains(plain, ",") || !strings.Contains(plain, "▪") {
		t.Error("the plains of the Ganges or the borders are missing")
	}
	send("/world=off")
	if m.layers.IsOn(relief.ID) || high() {
		t.Error("/world=off left the elevation showing")
	}
}

// TestDataEndToEnd: /data draws a file over the globe, plays its time
// steps, shows its key, tells /look about it, and goes away with
// /data=off. The files are in testdata.
func TestDataEndToEnd(t *testing.T) {
	m := interactive()
	send := func(text string) {
		t.Helper()
		next, _ := m.handleSend(text)
		m = next.(Model)
		for m.anim != nil {
			m.stepTeleport(time.Now())
		}
	}
	dir, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	style := func(name, glyph string) string {
		for i, n := range dataset.ColourNames() {
			if n == name {
				hex := dataset.Palette()[len(dataset.Palette())-len(dataset.ColourNames())+i]
				// The start of a run of cells in that colour.
				return strings.TrimSuffix(lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Render(glyph), "\x1b[0m")
			}
		}
		t.Fatalf("no colour %s", name)
		return ""
	}

	// Regions by category: states filled, their borders coloured, a key.
	send("/tp=usa,nevada")
	send("/data=" + dir + "/states.json")
	if m.data == nil || !strings.HasPrefix(m.status, "Data: Example vote (15 regions)") {
		t.Fatalf("status %q", m.status)
	}
	view := m.View()
	if !strings.Contains(view, style("blue", "░")) || !strings.Contains(view, style("red", "░")) {
		t.Error("the states are not filled in their parties' colours")
	}
	if !strings.Contains(view, style("blue", "▪")) {
		t.Error("borders inside a filled state keep the globe's colour")
	}
	plain := stripStyles(view)
	if !strings.Contains(plain, "EXAMPLE VOTE") || !strings.Contains(plain, "██ Blue party") {
		t.Error("the key is not on screen")
	}
	if m.busy(time.Now()) || m.dataPlaying(time.Now()) {
		t.Error("a still set keeps OLLIN busy")
	}

	// A storm: a path that grows, a circle that moves, steps that loop.
	send("/tp=cuba")
	send("/data=" + dir + "/storm.json -speed=sf90")
	if !m.data.Animated() || m.dataBeat != 90*time.Millisecond || m.dataFrame(time.Now()) != 0 {
		t.Fatalf("storm: beat %v frame %d", m.dataBeat, m.dataFrame(time.Now()))
	}
	now := time.Now()
	if !m.busy(now) || !m.dataPlaying(now) {
		t.Error("the first run-through is not what a play waits for")
	}
	first := stripStyles(m.View())
	m.dataSince = now.Add(-7 * m.dataBeat)
	last := stripStyles(m.View())
	if strings.Count(last, "╲")+strings.Count(last, "─") <= strings.Count(first, "╲")+strings.Count(first, "─") {
		t.Error("the path has not grown by the last step")
	}
	if !strings.Contains(last, "2026-09-04 12:00   8/8") || !strings.Contains(last, "Miami") {
		t.Error("the last step's time or a named point is missing")
	}
	// Round again: the loop holds the end, then starts over.
	m.dataSince = now.Add(-time.Duration(8+12) * m.dataBeat)
	if got := m.dataFrame(now); got != 7 {
		t.Errorf("the end is not held: frame %d", got)
	}
	m.dataSince = now.Add(-time.Duration(8+13) * m.dataBeat)
	if got := m.dataFrame(now); got != 0 {
		t.Errorf("the loop does not start over: frame %d", got)
	}
	if m.busy(now) || !m.dataPlaying(now) || m.layerBeat() == nil {
		t.Error("a loop past its first run must keep ticking without keeping a play waiting")
	}

	send("/look")
	report := strings.Join(m.panel.lines, "\n")
	m.panel = nil
	if !strings.Contains(report, `data:     "Example storm" (2 points, 8 circles, 1 path, 8 time steps)`) ||
		!strings.Contains(report, "loops, sf90") || !strings.Contains(report, "/data=off takes the data away") {
		t.Errorf("look:\n%s", report)
	}

	// Once: it stops on the last step and the heartbeat with it.
	send("/data=" + dir + "/storm.json -once")
	m.dataSince = time.Now().Add(-time.Hour)
	if m.dataFrame(time.Now()) != 7 || m.dataPlaying(time.Now()) || m.layerBeat() != nil {
		t.Error("-once does not come to rest on the last step")
	}

	// A grid, and a file that is wrong: the set showing stays.
	send("/tp=france")
	send("/data=" + dir + "/clouds.json")
	if v := stripStyles(m.View()); !strings.Contains(v, "▓") || !strings.Contains(v, "EXAMPLE CLOUD  (% cover)") {
		t.Error("no cloud over France")
	}
	held := m.data
	send("/data=" + dir + "/nothing.json")
	if m.data != held || !strings.Contains(m.status, "there is no file at") {
		t.Errorf("a missing file: status %q", m.status)
	}

	send("/data=off")
	if m.data != nil || strings.Contains(stripStyles(m.View()), "EXAMPLE CLOUD") {
		t.Error("/data=off left the data showing")
	}
}

// TestStopProgress: after ENTER the leaving is measured from 0 to 1,
// rising every step and reaching 1 on the step the globe stops, so what
// is timed by it (the logo's leaving) ends with the spin.
func TestStopProgress(t *testing.T) {
	m := Model{velocity: autoVelocity, zoom: 1}
	if p := m.stopProgress(); p != 0 {
		t.Errorf("progress %.3f before slowing, want 0", p)
	}
	last, speed := 0.0, m.velocity
	for step := 1; ; step++ {
		done := m.stepLeaving()
		p := m.stopProgress()
		if p <= last {
			t.Fatalf("progress did not rise on step %d: %.3f after %.3f", step, p, last)
		}
		if m.velocity > speed {
			t.Fatalf("the globe sped up on step %d", step)
		}
		last, speed = p, m.velocity
		if done {
			break
		}
	}
	if last != 1 || m.velocity != 0 {
		t.Errorf("progress %.3f and speed %.4f on the step the globe stops, want 1 and 0", last, m.velocity)
	}
}
