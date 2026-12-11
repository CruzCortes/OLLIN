// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus View
//
// The focus view (/focus): a piece of the world seen from the air, at an
// angle, as a landscape of lines. This file puts a frame of it together.
// Back to front:
//
//   the ground    contours, mesh, ridges, shore            (ground.go)
//   the night     dimming and town lights, if it is told   (night.go)
//   the rings     for a moment after an arrival            (travel.go)
//   the layers    whatever is on, from data                (layers.go)
//   the data set  if one is showing                        (data.go)
//   the lattice   the diamond grid on the glass            (lattice.go)
//   the tracker   boxes round what is bright, if it is on  (track.go)
//
// On the crossing of a journey none of that is drawn: only the portal
// and the lit strokes of the lattice (travel.go).
//
// Nothing here knows where its data comes from or what the keys are; the
// app (internal/tui/focus.go) owns those.

package iso

import (
	"math"
	"time"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
)

// TerrainID is the name of the ground itself among the layers.
const TerrainID = "terrain"

const (
	// riseTime is how long the ground takes to stand up on arrival.
	riseTime = 1400 * time.Millisecond
)

// View is the focus view.
type View struct {
	Cam     Camera
	Lattice bool // the diamond grid on the glass
	Track   bool // the tracker's boxes
	Labels  bool // names written by lines and pins
	Shading bool // the land's surface shaded, by height and by light

	heights Heights
	layers  []Layer
	hidden  map[string]bool
	since   time.Time // when the view arrived
	trip    *trip     // a journey to another place, under way; nil = none

	cv       Canvas
	g        *ground
	free     []bool // per cell, whether the lattice may rest there
	lattice  Lattice
	tracker  Tracker
	data     overlaid // the data set over the ground
	night    Night    // how dark the ground is; nil = day
	low, top float64  // metres: the land in view, last frame
	ranged   bool
}

// NewView makes a focus view over some ground.
func NewView(h Heights, layers ...Layer) *View {
	return &View{heights: h, layers: layers, hidden: map[string]bool{}, Lattice: true, Labels: true, Shading: true}
}

// Arrive aims the view somewhere new, facing north at the default tilt:
// the ground stands up afresh. A journey under way is dropped.
func (v *View) Arrive(lat, lon, span float64, now time.Time) {
	v.trip = nil
	v.arrive(Camera{Lat: lat, Lon: lon, Span: span, Tilt: DefaultTilt}, now)
}

// arrive puts the camera somewhere, with the ground still to stand up:
// the heights in view and the tracker start afresh, and the lattice is
// pulsed.
func (v *View) arrive(cam Camera, now time.Time) {
	v.Cam = cam
	v.Cam.Clamp()
	v.since, v.ranged = now, false
	v.tracker.Reset()
	v.lattice.Pulse(float64(v.cv.DotsW())/2, float64(v.cv.DotsH())/2, now)
}

// Settling reports whether the view is still on its way somewhere, or
// its ground still standing up or its rings still running.
func (v *View) Settling(now time.Time) bool {
	return v.trip != nil || now.Sub(v.since) < max(riseTime, ringTime)
}

// Layers are the layers there are, the ground first.
func (v *View) Layers() []string {
	out := []string{TerrainID}
	for _, l := range v.layers {
		out = append(out, l.ID())
	}
	return out
}

// Shown reports whether a layer is on.
func (v *View) Shown(id string) bool { return !v.hidden[id] }

// Show turns a layer on or off. It reports whether there is such a layer.
func (v *View) Show(id string, on bool) bool {
	for _, known := range v.Layers() {
		if known == id {
			v.hidden[id] = !on
			return true
		}
	}
	return false
}

// Glowing reports whether a pulse is still running through the lattice.
func (v *View) Glowing(now time.Time) bool { return v.Lattice && v.lattice.Busy(now) }

// Tracked is how many things the tracker is following and showing.
func (v *View) Tracked() int { return v.tracker.Count() }

// Pulse runs a ring through the lattice from the middle of the screen.
func (v *View) Pulse(now time.Time) {
	v.lattice.Pulse(float64(v.cv.DotsW())/2, float64(v.cv.DotsH())/2, now)
}

// Ground is the height of the land in view, lowest and highest, metres,
// as the last frames found it; ok is false until a frame has found land.
func (v *View) Ground() (low, high float64, ok bool) { return v.low, v.top, v.ranged }

/**
 * Paint - Draws a frame of the focus view
 * @param f - The frame; the whole of it is painted, but a frame under 8
 *            cells by 4 is left as it is
 * @param looks - The styles to draw in, one per colour of both lists
 *                Colours returns
 * @param now - Wall-clock time
 */
func (v *View) Paint(f *screen.Frame, looks Looks, now time.Time) {
	v.cv.Reset(f.W, f.H)
	cv := &v.cv
	if cv.W < 8 || cv.H < 4 {
		return
	}

	// The ground stands up over the first moments, and lies down again
	// as a journey sets off.
	leg, along := v.journey(now)
	cam := v.Cam
	rise := math.Min(float64(now.Sub(v.since))/float64(riseTime), 1)
	cam.Rise = 1 - math.Pow(1-rise, 3)
	if leg == legTurn {
		cam.Rise *= 1 - ease(along)
	}
	if leg == legCross {
		// Between places there is only the portal, being made.
		v.cross(cv, cam, along)
		// The lattice does not rest in the dark: it shows only where
		// the pulse that opens the portal lights it.
		v.free = v.free[:0]
		for range cv.dots {
			v.free = append(v.free, false)
		}
		if v.Lattice {
			v.lattice.Draw(cv, v.free, now)
		}
		cv.Flush(f, looks)
		return
	}

	base, _, _ := v.heights.Height(cam.Lat, cam.Lon, cam.Span/8)
	o := cam.optics(cv.DotsW(), cv.DotsH(), base)
	if !v.ranged {
		// Nothing is known of this ground yet: look before drawing.
		v.g = drawGround(cv, o, v.heights, 100, false, false, v.g)
		v.remember()
	}
	o.toneLow, o.toneHigh = v.low, v.top
	v.g = drawGround(cv, o, v.heights, contourStep(v.top-v.low), v.Shown(TerrainID), v.Shading && v.Shown(TerrainID), v.g)
	v.remember()
	if v.night != nil {
		v.layNight(cv)
	}

	stage := Stage{cv: cv, g: v.g, hs: v.heights, Labels: v.Labels, bounds: viewBounds(&o)}
	v.ripple(&stage, now)
	for _, l := range v.layers {
		if !v.Shown(l.ID()) {
			continue
		}
		l.Draw(&stage)
	}
	v.layData(&stage)

	if cap(v.free) < cv.W*cv.H {
		v.free = make([]bool, cv.W*cv.H)
	}
	v.free = v.free[:cv.W*cv.H]
	for i := range v.free {
		// The lattice rests only off the land: in the gaps between the
		// ground's own lines it would be a second grid over the first.
		v.free[i] = cv.dots[i] == 0 && cv.glyph[i] == 0 && !v.g.spot[i].Land
	}
	// What the tracker sees is the picture so far, before the glass.
	if v.Track {
		v.tracker.Watch(cv, now)
	}
	if v.Lattice {
		v.lattice.Draw(cv, v.free, now)
	}
	if v.Track {
		v.tracker.Draw(cv, func(x, y int) (Spot, bool) {
			if x < 0 || y < 0 || x >= cv.W || y >= cv.H {
				return Spot{}, false
			}
			// The ground nearest the cell, looking a little around it.
			for r := 0; r <= 3; r++ {
				for dy := -r; dy <= r; dy++ {
					for dx := -r; dx <= r; dx++ {
						if nx, ny := x+dx, y+dy; nx >= 0 && ny >= 0 && nx < cv.W && ny < cv.H {
							if sp := v.g.spot[ny*cv.W+nx]; sp.Land {
								return sp, true
							}
						}
					}
				}
			}
			return Spot{}, false
		})
	}
	cv.Flush(f, looks)
}

// remember keeps the heights in view for the next frame's tones and
// contours, closing on them rather than jumping.
func (v *View) remember() {
	if !v.g.any {
		return
	}
	if !v.ranged {
		v.low, v.top, v.ranged = v.g.low, v.g.high, true
		return
	}
	v.low += (v.g.low - v.low) * 0.3
	v.top += (v.g.high - v.top) * 0.3
}
