// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Wave
//
// The tsunami an earthquake raises. Make-believe like the rest of this
// package, but built from what is published about real ones, so that an
// earthquake off Japan reaches California when and roughly as it would.
// Each rule below says where it comes from; "ours" marks the ones that
// are this file's own simplification rather than anyone's finding.
//
// DOES ONE FORM   The rule the Pacific and Japanese warning centres
//                 publish: the earthquake must be under the sea or very
//                 near it, and at least magnitude 7.1. From 7.1 the wave
//                 threatens coasts within 300 km, from 7.6 within
//                 1,000 km, from 7.9 a whole ocean. (They also require a
//                 shallow earthquake; ours all are.)
//
// WHERE IT STARTS Along the whole break in the sea floor, not at a point:
//                 its length follows magnitude (Goda et al. 2016, fitted
//                 to a hundred tsunami-making earthquakes) — 100 km at
//                 M7.5, 500 km at M9. Ours: the break is taken as every
//                 cell of sea within half that length of the epicentre
//                 (and never less than 100 km), since the direction it
//                 runs in is not known.
//
// WHEN IT ARRIVES Speed is sqrt(g * depth); the quickest way round the
//                 land to every cell of sea is worked out once, when the
//                 wave is raised (see internal/world/ocean).
//
// HOW HIGH        Abe's rule for the height at a coast a distance away:
//                 10^(M - 5.55) / km, never more than 10^(0.5 M - 3.30)
//                 metres however close. It already includes the wave
//                 rising as it comes ashore. It is an average: harbours
//                 that focus waves get several times more (Crescent City,
//                 Hilo), and it knows nothing of the direction the wave
//                 is beamed in. Ours: the distance is measured along the
//                 way the wave came, round the land, not straight.
//
// WHAT IT DOES    From 0.3 m a coast is marked as reached; from 1 m it is
//                 damaged. How far inland the water goes follows height
//                 (0.06 * H^1.33 / n^2 metres over built-up ground), and
//                 of the people inside that strip the share who die is
//                 1.28 * H^1.16 percent where there were hours of warning
//                 (Japan 2011, Suppasri et al. 2016) and far worse where
//                 the wave came within half an hour (ours, drawn through
//                 Banda Aceh 2004: a tenth at 2 m, everyone at 8 m). Real
//                 tolls for the same height have differed tenfold.
//
// Time is compressed to watch it: an hour of the wave's travel passes in
// a second.

package ruin

import (
	"math"
	"time"

	"github.com/CruzCortes/OLLIN/internal/world/ocean"
)

// Tones for the sea and for a breaking fault, after the ruin tones (see
// Palette).
const (
	ToneCrest  uint8 = tones + iota // a wave of 3 m or more
	ToneWave                        // 1 m or more
	ToneSwell                       // 0.3 m or more
	ToneWake                        // less, and what trails behind
	ToneBreak                       // a fault as it breaks; the ground as it heaves
	ToneBroken                      // a fault that has broken; the first, faint wave
)

// The warning centres' ladder: the least magnitude for each reach.
const (
	LocalMagnitude    = 7.1 // coasts within localKm
	RegionalMagnitude = 7.6 // coasts within regionalKm
	OceanMagnitude    = 7.9 // a whole ocean

	localKm    = 300.0
	regionalKm = 1000.0

	// nearSeaKm is how close to the sea an epicentre on land may be and
	// still raise a wave ("very near the sea").
	nearSeaKm = 100.0
)

// Heights, in metres, at which a coast is reached and at which it is hurt.
const (
	ReachedMetres = 0.3
	DamageMetres  = 1.0
)

// How a wave is watched.
const (
	WaveHoursPerSecond = 1.0  // an hour of travel passes in a second
	waveLongest        = 36.0 // hours after which a wave is no longer followed
	waveTrail          = 3.0  // hours the sea stays ruffled behind the front
	surgeHours         = 0.6  // how long a reached shore is shown surging
	frontHours         = 0.3  // the least thickness the front is drawn with
	openSeaKmh         = 700  // a wave's speed over the deep ocean
)

// Wave is a tsunami crossing the sea.
type Wave struct {
	Lat, Lon  float64
	Magnitude float64
	Start     time.Time
	ReachKm   float64 // how far it is followed; 0 = across the ocean
	Highest   float64 // the most it can be at any coast, metres

	sea   *ocean.Sea
	field *ocean.Field
	far   float64 // height in metres times distance in km, far from the source
	// For every cell on or beside a coast the wave reaches: when, and
	// how high. ocean.Never where it does not.
	floodAt []float32
	floodH  []float32
	last    float64 // hours until the last coast is reached
}

// RuptureKm is how long the break in the sea floor is for a magnitude
// (Goda et al. 2016), held at 1,000 km for the very largest.
func RuptureKm(magnitude float64) float64 {
	return math.Min(math.Pow(10, -1.5021+0.4669*magnitude), 1000)
}

// Why an earthquake raised no wave.
const (
	NoWaveTooSmall = "too small: a tsunami needs M7.1 or more"
	NoWaveInland   = "too far inland"
	NoWaveNoSea    = "no sea to cross"
)

/**
 * raise - Works out the tsunami an earthquake makes, if any
 *
 * The caller keeps the wave; raise does not add it to the State.
 *
 * @param lat, lon - Epicentre, degrees
 * @param magnitude - Moment magnitude
 * @param start - When the wave leaves
 * @returns *Wave - nil when none forms
 * @returns string - Why not, when none forms
 */
func (s *State) raise(lat, lon, magnitude float64, start time.Time) (*Wave, string) {
	if s.sea == nil {
		return nil, NoWaveNoSea
	}
	if magnitude < LocalMagnitude {
		return nil, NoWaveTooSmall
	}
	near := false
	s.sea.Within(lat, lon, nearSeaKm, func(i int32, _ float64) { near = near || s.sea.Wet(i) })
	if !near {
		return nil, NoWaveInland
	}

	var sources []int32
	s.sea.Within(lat, lon, math.Max(RuptureKm(magnitude)/2, nearSeaKm), func(i int32, _ float64) {
		if s.sea.Wet(i) {
			sources = append(sources, i)
		}
	})

	w := &Wave{
		Lat: lat, Lon: lon, Magnitude: magnitude, Start: start,
		Highest: math.Pow(10, 0.5*magnitude-3.30),
		sea:     s.sea,
		far:     math.Pow(10, magnitude-5.55),
	}
	switch {
	case magnitude < RegionalMagnitude:
		w.ReachKm = localKm
	case magnitude < OceanMagnitude:
		w.ReachKm = regionalKm
	}
	w.field = s.sea.Travel(sources, w.ReachKm)
	w.flood()
	return w, ""
}

// Splash: what a bomb in the sea raises. Unlike an earthquake it moves
// only the water under it, so the wave is steep, short and soon spent:
// the published rule of thumb is a height of 4.4 * sqrt(kilotons) / km,
// a metre or so a hundred kilometres from a megaton, and nothing that
// crosses an ocean. Ours: the yield is taken from the fireball's size.
const (
	splashKm       = 300.0 // how far it is followed
	splashHighest  = 30.0  // metres: the most it can be at any coast
	splashPerKm    = 2.0   // height-times-distance per km of fireball
	splashSourceKm = 60.0  // the sea this near the bomb is where it starts
)

// splash raises the wave of a bomb that lands in the sea, if it does.
func (s *State) splash(lat, lon, km float64, start time.Time) {
	if s.sea == nil || !s.sea.Wet(s.sea.Index(lat, lon)) {
		return
	}
	var sources []int32
	s.sea.Within(lat, lon, splashSourceKm, func(i int32, _ float64) {
		if s.sea.Wet(i) {
			sources = append(sources, i)
		}
	})
	w := &Wave{
		Lat: lat, Lon: lon, Start: start, ReachKm: splashKm,
		Highest: splashHighest, sea: s.sea, far: splashPerKm * km,
	}
	w.field = s.sea.Travel(sources, splashKm)
	w.flood()
	s.waves = append(s.waves, w)
}

// height is how high the wave is at a coast, having come km to get there.
func (w *Wave) height(km float64) float64 {
	return math.Min(w.Highest, w.far/math.Max(km, 1))
}

// distance is how far a cell is from the earthquake for the height rule:
// the way the wave came, but never less than the straight line from the
// epicentre. The wave starts along the whole break, so the way it came
// can be nothing at all for a coast hundreds of km from the epicentre,
// and Abe's distances are from the epicentre.
func (w *Wave) distance(i int32, km float64) float64 {
	lat, lon := w.sea.Centre(i)
	return math.Max(km, w.crow(lat, lon))
}

// crow is the straight-line distance from the epicentre, in km.
func (w *Wave) crow(lat, lon float64) float64 {
	return ocean.ArcKm(w.Lat, w.Lon, lat, lon)
}

// flood finds every stretch of coast the wave reaches. A coast is both
// the land beside the sea and the sea beside the land: at half a degree a
// cell, a harbour town may fall in either.
func (w *Wave) flood() {
	n := w.sea.Cells()
	w.floodAt, w.floodH = make([]float32, n), make([]float32, n)
	for i := range w.floodAt {
		w.floodAt[i] = ocean.Never
	}
	for i := int32(0); i < int32(n); i++ {
		at, km, coast := ocean.Never, float32(0), false
		if w.sea.Wet(i) {
			at, km = w.field.Hours[i], w.field.Km[i]
			w.sea.Around(i, func(j int32) { coast = coast || !w.sea.Wet(j) })
		} else {
			w.sea.Around(i, func(j int32) {
				if w.sea.Wet(j) && w.field.Hours[j] < at {
					at, km, coast = w.field.Hours[j], w.field.Km[j], true
				}
			})
		}
		if !coast || at == ocean.Never || float64(at) > waveLongest {
			continue
		}
		h := w.height(w.distance(i, float64(km)))
		if h < ReachedMetres {
			continue
		}
		w.floodAt[i], w.floodH[i] = at, float32(h)
		w.last = math.Max(w.last, float64(at))
	}
}

// Hours is how long the wave has been travelling at an instant, in the
// wave's own time; negative before it starts.
func (w *Wave) Hours(now time.Time) float64 {
	return now.Sub(w.Start).Seconds() * WaveHoursPerSecond
}

// Over reports whether the wave has reached its last coast and died down.
func (w *Wave) Over(now time.Time) bool { return w.Hours(now) > w.last+waveTrail }

// moving reports whether the wave has left and is not yet over.
func (w *Wave) moving(now time.Time) bool { return w.Hours(now) >= 0 && !w.Over(now) }

/**
 * wash - What the wave looks like at a place
 *
 * At sea: the front, then fainter crests in the ruffled water behind it
 * for waveTrail hours. On land: a reached shore, shown surging for a
 * while after the water comes in.
 *
 * @param hours - How long the wave has been travelling
 * @param band - How thick the front is drawn, in hours of travel
 * @param lat, lon - The place, degrees
 * @returns glyph - What to draw there
 * @returns tone - Its tone, brighter the higher the wave
 * @returns ok - False where the wave shows nothing
 */
func (w *Wave) wash(hours, band, lat, lon float64) (glyph rune, tone uint8, ok bool) {
	at, km, wet := w.field.At(w.sea, lat, lon)
	if !wet {
		i := w.sea.Index(lat, lon)
		if since := hours - float64(w.floodAt[i]); since >= 0 && since < math.Max(surgeHours, 2*band) {
			return '▒', toneFor(float64(w.floodH[i])), true
		}
		return 0, 0, false
	}
	since := hours - at
	if since < 0 || since > waveTrail || at > waveLongest {
		return 0, 0, false
	}
	tone = toneFor(w.height(math.Max(km, w.crow(lat, lon))))
	if since < band {
		return '≈', tone, true
	}
	// Behind the front the sea keeps heaving, each crest fainter.
	if tone >= ToneWake || math.Mod(since, 2.3*band) > band {
		return 0, 0, false
	}
	tone++
	if since > 1.5 {
		tone++
	}
	if tone > ToneWake {
		return 0, 0, false
	}
	return '~', tone, true
}

// toneFor is the tone a wave of a given height is drawn in.
func toneFor(metres float64) uint8 {
	switch {
	case metres >= 3:
		return ToneCrest
	case metres >= DamageMetres:
		return ToneWave
	case metres >= ReachedMetres:
		return ToneSwell
	}
	return ToneWake
}

// Built-up ground's roughness (Manning's n), and the width of coast a
// cell of the sea grid stands for, for the share of its people the water
// reaches.
const (
	roughness   = 0.03
	stripMetres = 55000.0
)

/**
 * harm - What the wave has done to a place by a given hour
 *
 * Nothing before the wave arrives or where it is under DamageMetres. The
 * dead are the share of the cell's people the water reaches, times the
 * share of those it kills, which is far higher for a coast reached within
 * half an hour.
 *
 * @param hours - How long the wave has been travelling
 * @param lat, lon - The place, degrees
 * @returns out - How much of its lights are out, 0..0.95
 * @returns dead - The share of its people dead, 0..1
 */
func (w *Wave) harm(hours, lat, lon float64) (out, dead float64) {
	i := w.sea.Index(lat, lon)
	at := float64(w.floodAt[i])
	h := float64(w.floodH[i])
	if hours < at || h < DamageMetres {
		return 0, 0
	}
	out = math.Min(math.Max((h-DamageMetres)/7, 0.1), 0.95)

	reached := math.Min(0.06*math.Pow(h, 1.33)/(roughness*roughness)/stripMetres, 1)
	var fatal float64
	switch {
	case at >= 0.5: // hours of warning
		fatal = 0.0128 * math.Pow(h, 1.16)
	case h < 2:
		fatal = 0.05 * h
	default:
		fatal = 0.10 + 0.15*(h-2)
	}
	return out, reached * math.Min(fatal, 1)
}

// SetSea gives the world an ocean for tsunamis to cross. Without one,
// earthquakes raise no waves.
func (s *State) SetSea(sea *ocean.Sea) *State {
	s.sea = sea
	return s
}

// Waves lists the tsunamis raised so far, oldest first.
func (s *State) Waves() []*Wave { return s.waves }

// Washing reports whether any wave is crossing the sea at an instant.
func (s *State) Washing(now time.Time) bool {
	for _, w := range s.waves {
		if w.moving(now) {
			return true
		}
	}
	return false
}

/**
 * Wash - What the sea looks like, place by place
 * @param now - The instant asked about
 * @param cellKm - How much sea one cell of the screen shows. The front
 *                 is drawn at least a cell and a half thick, so that it
 *                 is an unbroken line from far out as well as close in.
 * @returns func - Maps a place (degrees) to a glyph and tone; ok false
 *                 where the sea is calm. nil when no wave is moving.
 */
func (s *State) Wash(now time.Time, cellKm float64) func(lat, lon float64) (glyph rune, tone uint8, ok bool) {
	type live struct {
		w     *Wave
		hours float64
	}
	var moving []live
	for _, w := range s.waves {
		if w.moving(now) {
			moving = append(moving, live{w, w.Hours(now)})
		}
	}
	if len(moving) == 0 {
		return nil
	}
	band := math.Max(frontHours, 1.6*cellKm/openSeaKmh)
	return func(lat, lon float64) (rune, uint8, bool) {
		for _, m := range moving {
			if g, t, ok := m.w.wash(m.hours, band, lat, lon); ok {
				return g, t, true
			}
		}
		return 0, 0, false
	}
}
