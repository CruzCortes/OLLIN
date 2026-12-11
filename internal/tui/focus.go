// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// TUI: The Focus View
//
// The app's side of /focus. The picture is internal/ui/iso's; this file
// is everything that decides what the picture is of:
//
//   arriving   /focus=<place> flies the globe there first, then swaps the
//              globe for the close view, whose ground stands up; from
//              inside the close view it travels there without leaving
//              (internal/ui/iso/travel.go)
//   the keys   flying the camera about, once there
//   the layers what is drawn over the ground, each made here from data
//              the app already holds (state lines, peaks, airports)
//   leaving    Esc or /focus=off: back to the globe, over the same place
//
// To add a layer: write the function that finds its things in a
// rectangle of the world, and add an iso.Lines or iso.Pins of it in
// focusLayers.

package tui

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/globe"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	"github.com/CruzCortes/OLLIN/internal/ui/iso"
	"github.com/CruzCortes/OLLIN/internal/ui/overlay"
	"github.com/CruzCortes/OLLIN/internal/ui/screen"
	"github.com/CruzCortes/OLLIN/internal/world/aviation"
	worldcore "github.com/CruzCortes/OLLIN/internal/world/core"
	"github.com/CruzCortes/OLLIN/internal/world/faults"
	"github.com/CruzCortes/OLLIN/internal/world/sky"
	"github.com/CruzCortes/OLLIN/internal/world/terrain"
)

// focusBeat is the heartbeat while the focus view has something moving in
// it: a pulse in the lattice, the tracker, a journey, the ground standing
// up.
const focusBeat = 100 * time.Millisecond

// What one key does to the camera, and what the view draws at which span.
const (
	focusFly    = 0.07 // a key's flight, as a share of the screen
	focusClimb  = 1.18 // a key's climb or descent, as a ratio of the span
	focusTurn   = 15.0 // degrees
	focusTiltBy = 4.0  // degrees

	focusNamesMin = 250.0 // km: closer in than this, state names are not written
	// focusLinesMin is how close in the state lines stop being drawn, km.
	// They are drawn for a view of the country: from close up they are a
	// few long straight strokes that miss the shore the ground shows.
	focusLinesMin = 200.0

	// focusHint is the status line when the view opens: its keys.
	focusHint = "arrows fly   q/a down, up   z/x turn   n north   w/s tilt   h shading   t tracker   g lattice   l labels   esc globe"
)

// The parts of the view that are not layers, by the names /focus takes.
const (
	partLabels  = "labels"
	partLattice = "lattice"
	partTracker = "tracking"
	partShading = "shading"
)

// closeUp is the focus view and what the app knows about it. Shared by
// every copy of the model.
type closeUp struct {
	view    *iso.View
	ground  *terrain.Terrain
	looks   iso.Looks
	on      bool                 // the focus view is what is on screen
	pending *effects.FocusEffect // where to open once the globe has flown there
	label   string               // the place /focus was sent to

	// The world layers the view draws on its ground (/world): which of
	// the fault lines, and the night.
	faultsOnly string
	dayNight   *sky.DayNight
	night      bool
}

// focusWorld are the world layers (/world) the focus view draws.
var focusWorld = []string{faults.ID, sky.DayNightID}

/**
 * newCloseUp - Makes the focus view over the ground there is
 *
 * With no ground (the data did not load) there is no view, and /focus is
 * not offered at all. The other data may each be nil: its layer is then
 * left out.
 *
 * @param ground - The terrain
 * @param states - State outlines, for the state lines and their names
 * @param airports - For the airports layer
 * @param faultMap - For the fault lines
 * @param dayNight - For the night and its city lights
 * @param styles - The styles the screen's cells refer to
 * @returns *closeUp - Never nil; its view is nil when there is no ground
 */
func newCloseUp(ground *terrain.Terrain, states []geo.Feature, airports *aviation.Set, faultMap *faults.Set, dayNight *sky.DayNight, styles *screen.Styles) *closeUp {
	ink, grounds := iso.Colours(faults.Palette()...)
	c := &closeUp{ground: ground, dayNight: dayNight, looks: iso.Looks{Tones: overlay.Palette(styles, ink)}}
	for _, bg := range grounds {
		row := make([]screen.Style, len(ink))
		for i, fg := range ink {
			row[i] = overlay.OnBackground(styles, fg, bg)
		}
		c.looks.Shaded = append(c.looks.Shaded, row)
	}
	if ground != nil {
		layers := focusLayers(ground, states, airports)
		if faultMap != nil {
			layers = append(layers, faultLines(faultMap, &c.faultsOnly))
		}
		c.view = iso.NewView(ground, layers...)
		c.view.Show(faults.ID, false) // off until /world=faults
	}
	return c
}

/**
 * world - Brings the view in step with the world layers
 *
 * /world switches layers for the globe and the focus view alike; this
 * is where the focus view hears of it, before each frame it paints.
 *
 * @param layers - The world's layers and which are on
 * @param strength - How visible the day/night cycle is, 0 to 1
 * @param now - Wall-clock time, for where the sun is
 */
func (c *closeUp) world(layers *worldcore.Set, strength float64, now time.Time) {
	c.faultsOnly = layers.Variant(faults.ID)
	c.view.Show(faults.ID, layers.IsOn(faults.ID))
	c.night = strength > 0 && c.dayNight != nil
	if !c.night {
		c.view.ShowNight(nil)
		return
	}
	sun := sky.SunAt(now)
	c.view.ShowNight(func(lat, lon, degPerCell float64) (dark, light float64) {
		dark, light = c.dayNight.Night(lat, lon, degPerCell, sun)
		return dark * strength, light
	})
}

// faultNames is how many faults in view are named.
const faultNames = 5

/**
 * faultLines - The fault map as a layer on the ground
 *
 * The plate boundaries in red and the faults inside the plates in pale
 * yellow, as on the globe, the longest of them named.
 *
 * @param set - The faults
 * @param only - Which to draw, read at every frame: faults.OnlyMain,
 *               faults.OnlyOthers, or "" for both
 * @returns iso.Layer - The layer, under the fault map's own ID
 */
func faultLines(set *faults.Set, only *string) iso.Layer {
	return &iso.Lines{Id: faults.ID, Find: func(b iso.Bounds, span float64) []iso.Line {
		var out []iso.Line
		type name struct {
			line int
			f    *faults.Fault
			at   [2]float64
		}
		var named []name
		set.Within(b.South, b.North, b.West, b.East, func(f *faults.Fault, runs [][][]float64, mid [2]float64) {
			if (f.Major && *only == faults.OnlyOthers) || (!f.Major && *only == faults.OnlyMain) {
				return
			}
			tone := iso.ToneExtra(int(faults.ToneOther))
			if f.Major {
				tone = iso.ToneExtra(int(faults.ToneMajor))
			}
			for n, run := range runs {
				out = append(out, iso.Line{Points: run, Tone: tone})
				if n == 0 && f.Name != "" && b.Holds(mid[1], mid[0]) {
					named = append(named, name{len(out) - 1, f, mid})
				}
			}
		})
		// Only the few longest are named, the plate boundaries first:
		// there are dozens in view, and their names would bury the land.
		sort.SliceStable(named, func(i, j int) bool {
			if named[i].f.Major != named[j].f.Major {
				return named[i].f.Major
			}
			return named[i].f.LengthKm > named[j].f.LengthKm
		})
		for _, n := range named[:min(len(named), faultNames)] {
			out[n.line].Name, out[n.line].At = n.f.Name, n.at
		}
		// The plate boundaries last: they go over the other faults.
		sort.SliceStable(out, func(i, j int) bool { return out[i].Tone > out[j].Tone })
		return out
	}}
}

// showing reports whether the focus view is on screen.
func (c *closeUp) showing() bool { return c != nil && c.on }

// live reports whether the focus view has anything moving in it.
func (c *closeUp) live(now time.Time) bool {
	return c.showing() && (c.view.Glowing(now) || c.view.Track || c.view.Settling(now))
}

/**
 * focusLayers - The layers over the ground, in the order they are listed
 *
 * State lines (with the states' names from far enough out), peaks, and
 * the airports when there are any.
 *
 * @param ground - The terrain, for the peaks
 * @param states - State outlines
 * @param airports - The airports; nil leaves that layer out
 * @returns []iso.Layer - The layers
 */
func focusLayers(ground *terrain.Terrain, states []geo.Feature, airports *aviation.Set) []iso.Layer {
	layers := []iso.Layer{
		&iso.Lines{Id: "borders", Tone: iso.ToneLine, Find: func(b iso.Bounds, span float64) []iso.Line {
			var out []iso.Line
			if span < focusLinesMin {
				return out
			}
			for i := range states {
				s := &states[i]
				if !b.Meets(s.BBox) {
					continue
				}
				for n, ring := range s.OuterRings() {
					l := iso.Line{Points: ring}
					if n == 0 && span >= focusNamesMin {
						l.Name, l.At = strings.ToUpper(s.Name), s.Centroid
					}
					out = append(out, l)
				}
			}
			return out
		}},
		&iso.Pins{Id: "peaks", Mark: '▲', Tone: iso.ToneHUD, Most: 6, Find: peakFinder(ground)},
	}
	if airports != nil {
		layers = append(layers, &iso.Pins{Id: "airports", Mark: '◆', Tone: iso.ToneAccent, Most: 6,
			Find: func(b iso.Bounds, most int) []iso.Pin {
				var out []iso.Pin
				all := airports.All() // the biggest first
				for i := range all {
					if a := &all[i]; b.Holds(a.Lat, a.Lon) {
						name := a.IATA
						if a.City != "" {
							name += " " + a.City
						}
						if out = append(out, iso.Pin{Lat: a.Lat, Lon: a.Lon, Name: name}); len(out) >= most {
							break
						}
					}
				}
				return out
			}})
	}
	return layers
}

/**
 * peakFinder - Makes the search for the peaks in view
 *
 * Looking for them is the one costly search a frame makes, so the answer
 * is kept until an edge of the view has moved by about an eighth of its
 * width.
 *
 * @param ground - The terrain
 * @returns func - For a rectangle of the world, at most so many peaks,
 *                 each named by its height in metres
 */
func peakFinder(ground *terrain.Terrain) func(b iso.Bounds, most int) []iso.Pin {
	var kept iso.Bounds
	var pins []iso.Pin
	return func(b iso.Bounds, most int) []iso.Pin {
		slack := (b.East - b.West) * 0.12
		if pins != nil && math.Abs(b.West-kept.West) < slack && math.Abs(b.East-kept.East) < slack &&
			math.Abs(b.South-kept.South) < slack && math.Abs(b.North-kept.North) < slack {
			return pins
		}
		kept, pins = b, []iso.Pin{}
		for _, p := range ground.Peaks(b.South, b.North, b.West, b.East, most) {
			pins = append(pins, iso.Pin{Lat: p.Lat, Lon: p.Lon, Name: grouped(int64(p.Metres)) + " m"})
		}
		return pins
	}
}

// cityFinder finds cities for /focus. The cities OLLIN knows are the ones
// its airports serve.
type cityFinder struct {
	airports *aviation.Set
	states   []geo.Feature
}

/**
 * City - Finds a city by name (maptools.Cities)
 *
 * Of two cities of a name, the one with the busier airport is found.
 *
 * @param name - The city
 * @param in - The state or country it must be in; nil for anywhere
 * @returns lat, lon - Its airport's position, degrees
 * @returns label - The city with its state ("Denver, Colorado"); with
 *                  the country it was asked for in when the state is not
 *                  known or has the city's own name; else the city alone
 * @returns ok - False when no airport serves a city of that name there
 */
func (c cityFinder) City(name string, in *geo.Feature) (lat, lon float64, label string, ok bool) {
	if c.airports == nil {
		return 0, 0, "", false
	}
	name = strings.TrimSpace(name)
	all := c.airports.All()
	for i := range all {
		a := &all[i]
		if !strings.EqualFold(a.City, name) {
			continue
		}
		if in != nil && !in.Contains(a.Lon, a.Lat) {
			continue
		}
		// Named with its state; when the state has the city's own name
		// (Tokyo) or is not known, with the country asked for, if any.
		within := in
		if in == nil || in.Parent == "" {
			if s := c.stateAt(a.Lat, a.Lon); s != nil && !strings.EqualFold(s.Name, a.City) {
				within = s
			}
		}
		label = a.City
		if within != nil {
			label += ", " + within.Name
		}
		return a.Lat, a.Lon, label, true
	}
	return 0, 0, "", false
}

/**
 * State - Finds a state or province by name (maptools.Cities)
 *
 * @param name - Its whole name or its code, in any case
 * @returns geo.Feature - The state
 * @returns bool - False when none has it, or more than one in the world
 */
func (c cityFinder) State(name string) (geo.Feature, bool) {
	var found *geo.Feature
	for i := range c.states {
		if s := &c.states[i]; strings.EqualFold(s.Name, name) || strings.EqualFold(s.ID, name) {
			if found != nil {
				return geo.Feature{}, false
			}
			found = s
		}
	}
	if found == nil {
		return geo.Feature{}, false
	}
	return *found, true
}

// stateAt is the state a position is in, or nil.
func (c cityFinder) stateAt(lat, lon float64) *geo.Feature {
	for i := range c.states {
		if s := &c.states[i]; s.ContainsBBox(lon, lat) && s.Contains(lon, lat) {
			return s
		}
	}
	return nil
}

/**
 * applyFocus - Carries out /focus
 *
 * What the tool could not check (whether there is ground under "here",
 * whether a layer by that name exists) is checked here, and said in the
 * command's status line.
 *
 * @param ef - What the tool asked for
 */
func (m *Model) applyFocus(ef effects.FocusEffect) {
	c := m.closeUp
	if c.view == nil {
		m.aside = "the close-up data did not load"
		return
	}
	now := time.Now()
	if ef.Off {
		if !c.on && c.pending == nil {
			m.aside = "the focus view is not open"
		}
		m.leaveFocus()
		return
	}

	if !ef.Move && !c.on && c.pending == nil {
		m.aside = "the focus view is not open: /focus=<place> opens it"
		return
	}

	var notes []string
	for _, name := range ef.Show {
		notes = append(notes, m.focusPart(name, true))
	}
	for _, name := range ef.Hide {
		notes = append(notes, m.focusPart(name, false))
	}
	if ef.Track != "" {
		c.view.Track = ef.Track == "on"
	}

	switch {
	case ef.Move:
		if ef.Here {
			ef.Lat, ef.Lon = globe.CenterCoord(m.globe)
			if c.on {
				ef.Lat, ef.Lon = c.view.Cam.Lat, c.view.Cam.Lon
			}
			ef.Label = m.locator.Locate(ef.Lat, ef.Lon, maxZoom)
			if ef.SpanKm <= 0 {
				ef.SpanKm = clamp(40000/math.Max(m.zoom, 1)/8, 90, 1500)
			}
		}
		if !c.ground.Covers(ef.Lat, ef.Lon) {
			notes = append(notes, "no close-up data here")
			break
		}
		if c.on {
			// Already close up: travel there without leaving the view.
			span := ef.SpanKm
			if span <= 0 {
				span = c.view.Cam.Span
			}
			c.view.Travel(ef.Lat, ef.Lon, span, now)
			c.label = ef.Label
			m.focusPose(ef)
			break
		}
		// Fly the globe there, then open.
		c.pending = &ef
		m.mark = nil
		m.startTeleport(effects.TeleportEffect{Lat: ef.Lat, Lon: ef.Lon, Zoom: focusGlobeZoom(ef.SpanKm), Label: ef.Label})
	}

	if !ef.Move && c.on {
		if ef.SpanKm > 0 {
			c.view.Cam.Span = ef.SpanKm
			c.view.Cam.Clamp()
			c.view.Pulse(now)
		}
		m.focusPose(ef)
	}

	var said []string
	for _, n := range notes {
		if n != "" {
			said = append(said, n)
		}
	}
	m.aside = strings.Join(said, "   ")
}

// focusGlobeZoom is the globe zoom that frames about as much ground as a
// focus view of a span, so the swap from one to the other is not a jump.
func focusGlobeZoom(spanKm float64) float64 {
	return clamp(9000/math.Max(spanKm, 1), 2, maxZoom)
}

/**
 * focusPart - Turns a layer or a part of the view on or off
 *
 * @param name - A layer of the view, a world layer it draws, or labels,
 *               lattice, shading, tracking
 * @param on - The state it is to end up in
 * @returns string - What to tell the user when there is no such thing
 */
func (m *Model) focusPart(name string, on bool) string {
	v := m.closeUp.view
	switch name {
	case partLabels, "names":
		v.Labels = on
	case partLattice, "grid":
		v.Lattice = on
	case partShading, "shade", "relief":
		v.Shading = on
	case partTracker, "tracker", "track", "blobs":
		v.Track = on
	default:
		// A world layer is switched for the globe as well: there is
		// one switch, and /world works it too.
		if l, ok := m.layers.Resolve(name); ok && slices.Contains(focusWorld, l.ID) {
			m.setLayer(l.ID, on, "")
			return ""
		}
		if !v.Show(name, on) {
			return "no layer called " + name + " (there are: " + strings.Join(v.Layers(), ", ") + ", labels, lattice, shading, tracking)"
		}
	}
	return ""
}

/**
 * openFocus - Swaps the globe for the focus view, aimed at a place
 *
 * The keys go to the view from here on, and the status line shows what
 * they are.
 *
 * @param ef - Where, how wide (300 km when not given) and the pose
 * @param now - Wall-clock time: when the ground begins to stand up
 */
func (m *Model) openFocus(ef effects.FocusEffect, now time.Time) {
	c := m.closeUp
	span := ef.SpanKm
	if span <= 0 {
		span = 300
	}
	c.view.Arrive(ef.Lat, ef.Lon, span, now)
	m.focusPose(ef)
	c.on, c.pending, c.label = true, nil, ef.Label
	// The keys now drive the close view. The input is put down with
	// them, so it does not go on looking like the place being typed in.
	m.focus = focusGlobe
	m.input.Blur()
	m.status, m.statusUntil = focusHint, now.Add(3*statusDuration)
}

// focusPose turns and tilts the camera as an effect asks.
func (m *Model) focusPose(ef effects.FocusEffect) {
	v := m.closeUp.view
	if ef.HasTilt {
		v.Cam.Tilt = ef.Tilt
		v.Cam.Clamp()
	}
	if ef.HasHeading {
		v.Face(ef.Heading)
	}
}

// focusLanded opens the focus view if the flight that just ended was on
// its way to one.
func (m *Model) focusLanded(now time.Time) {
	if p := m.closeUp.pending; p != nil && m.anim == nil {
		m.openFocus(*p, now)
	}
}

// leaveFocus goes back to the globe, over the place the camera was.
func (m *Model) leaveFocus() {
	c := m.closeUp
	c.pending = nil
	if !c.on {
		return
	}
	c.on = false
	cam := c.view.Cam
	m.anim, m.animNext = nil, nil
	m.globe.RotationX = clamp(cam.Lat*math.Pi/180, -maxPitch, maxPitch)
	m.globe.RotationY = (-90 - cam.Lon) * math.Pi / 180
	m.zoom = focusGlobeZoom(cam.Span)
	m.applyZoom()
}

/**
 * focusKey - Takes a key in the focus view
 *
 * The arrows fly the camera, q and a take it down and up, z and x turn
 * it, n faces north, w and s tilt it; h, t, g and l switch the shading,
 * the tracker, the lattice and the labels. A key that is not one of
 * these does nothing.
 *
 * @param key - The key, as Bubble Tea names it
 */
func (m *Model) focusKey(key string) {
	v := m.closeUp.view
	cam := &v.Cam
	switch key {
	case "up":
		cam.Fly(focusFly, 0)
	case "down":
		cam.Fly(-focusFly, 0)
	case "left":
		cam.Fly(0, -focusFly)
	case "right":
		cam.Fly(0, focusFly)
	case "q":
		cam.Span /= focusClimb
	case "a":
		cam.Span *= focusClimb
	// The ground swings the way the key points: x carries what is on
	// the left round to the right, so the camera itself turns left.
	case "z":
		cam.Heading += focusTurn
	case "x":
		cam.Heading -= focusTurn
	case "w":
		cam.Tilt += focusTiltBy
	case "s":
		cam.Tilt -= focusTiltBy
	case "n":
		cam.Heading = 0
	case "h":
		v.Shading = !v.Shading
	case "t":
		v.Track = !v.Track
	case "g":
		v.Lattice = !v.Lattice
	case "l":
		v.Labels = !v.Labels
	default:
		return
	}
	cam.Clamp()
	switch key {
	case "up", "down", "left", "right", "q", "a", "z", "x", "n":
		v.Pulse(time.Now()) // the lattice answers movement, and only that
	}
}

// focusPlace is the name of where the camera is aimed.
func (m Model) focusPlace() string {
	cam := m.closeUp.view.Cam
	return m.locator.Locate(cam.Lat, cam.Lon, maxZoom)
}

/**
 * focusRows - The focus view's readout, as two columns
 *
 * What the view is of and how it is being looked at: the place, the
 * span, the heading and tilt, the heights in view, the layers that are
 * on, and the tracker's count while it runs.
 *
 * @returns labels - The left column
 * @returns figures - The right column
 */
func (m Model) focusRows() (labels, figures []string) {
	c := m.closeUp
	v := c.view
	add := func(l, f string) { labels, figures = append(labels, l), append(figures, f) }
	add("FOCUS", c.label)
	add("ACROSS", grouped(int64(math.Round(v.Cam.Span)))+" km")
	add("FACING", fmt.Sprintf("%s, looking down %.0f°", compass(v.Cam.Heading), v.Cam.Tilt))
	if lo, hi, ok := v.Ground(); ok {
		add("GROUND", fmt.Sprintf("%s to %s m", grouped(int64(lo)), grouped(int64(hi))))
	}
	var on []string
	for _, id := range v.Layers() {
		if v.Shown(id) {
			on = append(on, id)
		}
	}
	if c.night {
		on = append(on, "night")
	}
	add("LAYERS", strings.Join(on, " "))
	if v.Track {
		add("TRACKING", fmt.Sprintf("%02d", v.Tracked()))
	}
	return labels, figures
}

/**
 * focusInWords - The focus view, for /look
 *
 * @returns []string - Where the camera is, then the readout a line a
 *                     row, then the parts switched off; one line while
 *                     the globe is still flying there; nil when the view
 *                     is neither open nor on its way
 */
func (m Model) focusInWords() []string {
	c := m.closeUp
	if !c.showing() {
		if c != nil && c.pending != nil {
			return []string{"on the way to " + c.pending.Label}
		}
		return nil
	}
	labels, figures := m.focusRows()
	out := []string{fmt.Sprintf("%s (the camera is over %s, %s)", c.label, m.focusPlace(),
		formatCoord(c.view.Cam.Lat, c.view.Cam.Lon))}
	for i := 1; i < len(labels); i++ {
		out = append(out, strings.ToLower(labels[i])+": "+figures[i])
	}
	var off []string
	if !c.view.Labels {
		off = append(off, partLabels)
	}
	if !c.view.Lattice {
		off = append(off, partLattice)
	}
	if !c.view.Shading {
		off = append(off, partShading)
	}
	if !c.view.Track {
		off = append(off, partTracker)
	}
	if len(off) > 0 {
		out = append(out, "off: "+strings.Join(off, ", "))
	}
	return append(out, "the globe is not on screen; /focus=off returns to it")
}

// compass names a heading.
func compass(deg float64) string {
	names := []string{"north", "north-east", "east", "south-east", "south", "south-west", "west", "north-west"}
	return names[int(math.Round(deg/45))%8]
}
