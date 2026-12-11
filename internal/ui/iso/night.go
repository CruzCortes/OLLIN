// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus View: Night
//
// The day/night cycle on the ground. The view knows nothing of the sun:
// it is told, place by place, how dark it is and how bright the lights
// there are (see Night), and does three things with that:
//
//   1. The ground's lines step down toward the dimmest, one step in
//      twilight and two in full dark.
//   2. The land's surface, shaded blue-gray by day, darkens in twilight
//      and turns to navy in full dark.
//   3. Where there are lights on land, the lines running through the
//      cell are lit ember, amber or warm yellow by how bright the lights
//      are, and a cell with no lines gets one to three dots of its own:
//      a town is a scatter, a city a glow that follows the ground.
//
// It is laid straight after the ground and before anything else, so
// borders, pins, names and data are drawn over the night undimmed.

package iso

import "github.com/CruzCortes/OLLIN/internal/world/dataset"

// Night says how dark a place is (0 = day, 1 = full night) and how
// bright its lights (0 = none, 1 = a city's core). degPerCell is how
// much ground a cell of the screen covers.
type Night func(lat, lon, degPerCell float64) (dark, light float64)

const (
	nightShades = 3    // tints of the land's surface at night
	nightFrom   = 0.05 // darker than this, the ground starts to dim
	nightFull   = 0.5  // and from here it is night
	litFrom     = 0.08 // a light dimmer than this (with the dusk) is not drawn
	litTown     = 0.45 // lights this bright are amber
	litCity     = 0.72 // and this bright, warm yellow
)

// NightPalette is the land's surface at night, darkest first: navy.
func NightPalette() []string { return []string{"#080B16", "#0C1122", "#11182E"} }

// LitPalette is the colour of lights, dimmest first: ember, amber, warm
// yellow. They follow the ramp of the globe's night lights
// (internal/world/sky).
func LitPalette() []string { return []string{"#8A6422", "#C28A2C", "#FFE394"} }

// toneLit is the tone of LitPalette()[i].
func toneLit(i int) Tone { return ToneData + Tone(len(dataset.Palette())+i) }

// ShowNight sets what tells the view how dark the ground is; nil for
// plain day.
func (v *View) ShowNight(n Night) { v.night = n }

// dimmer is the ground's tones from dimmest to brightest: night steps a
// line down it.
var dimmer = [...]Tone{ToneFar, ToneLow, ToneMid, ToneHigh, TonePeak}

/**
 * layNight - Dims the ground just drawn and lights its towns
 *
 * It must come straight after drawGround: it reads the ground behind
 * each cell from that walk, and leaves alone any cell with a character
 * in it. The view's night must be set.
 *
 * @param cv - The canvas, with the ground on it
 */
func (v *View) layNight(cv *Canvas) {
	g := v.g
	perCell := v.Cam.Span / kmPerDegree / float64(cv.W)
	nightBase := Shades + len(dataset.Palette())
	known := func(sp Spot) bool { return sp.Lat != 0 || sp.Lon != 0 }
	for x := 0; x < cv.W; x++ {
		// Not every cell knows its place: one that does not is as dark
		// as the nearest above it that does (the first, for the top).
		dark := -1.0
		for y := 0; y < cv.H && dark < 0; y++ {
			if sp := g.spot[y*cv.W+x]; known(sp) {
				dark, _ = v.night(sp.Lat, sp.Lon, perCell)
			}
		}
		if dark < 0 {
			continue
		}
		for y := 0; y < cv.H; y++ {
			i := y*cv.W + x
			sp, light := g.spot[i], 0.0
			if known(sp) {
				dark, light = v.night(sp.Lat, sp.Lon, perCell)
			}
			if dark < nightFrom || cv.glyph[i] != 0 {
				continue
			}
			steps := 1
			if dark >= nightFull {
				steps = 2
			}
			switch t := cv.tone[i]; {
			case t == ToneWater && steps == 2:
				cv.tone[i] = ToneFar
			default:
				for k, rung := range dimmer {
					if rung == t {
						cv.tone[i] = dimmer[max(k-steps, 0)]
					}
				}
			}
			if s := int(cv.shade[i]); s >= 1 && s <= Shades {
				if steps == 2 {
					cv.shade[i] = uint8(nightBase + 1 + (s-1)*nightShades/Shades)
				} else {
					cv.shade[i] = uint8(max(s-2, 1))
				}
			}
			if !sp.Land || light*dark < litFrom {
				continue
			}
			level := 0 // a village; then a town, then a city
			if light >= litCity {
				level = 2
			} else if light >= litTown {
				level = 1
			}
			if cv.dots[i] == 0 {
				// No line to light: dots of its own, more for more
				// light, where its place on Earth puts them.
				h := mixBits(uint64(int64(sp.Lat*400))<<32 ^ uint64(uint32(int32(sp.Lon*400))))
				for n := 0; n <= level; n++ {
					cv.dots[i] |= 1 << (h >> (8 * n) % 8)
				}
			}
			cv.tone[i] = toneLit(level)
		}
	}
}
