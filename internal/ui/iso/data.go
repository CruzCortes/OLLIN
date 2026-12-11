// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Data
//
// A data set (/data) drawn over the focus view's ground: the same set,
// read by the same engine (internal/world/dataset) that draws it over
// the globe, so a file is one picture in either view.
//
// The engine is asked what falls in each cell of the picture, given the
// place each cell shows and where a place lands on the canvas; this file
// answers both from the ground as it was just drawn. What comes back is
// laid down the focus view's way:
//
//   fills     (regions, the inside of circles, grids) tint the cell
//             behind the ground's lines, so the hills still show through
//   lines     (paths, circles' rims) are drawn in dots over the ground,
//             following its rises and cut where a hill hides them
//   markers   and names go on top, as characters

package iso

import (
	"math"

	"github.com/CruzCortes/OLLIN/internal/world/dataset"
)

// ToneData is the first of the data set's tones on the canvas: the tone
// of dataset.Palette()[i] is ToneData + i.
const ToneData = toneCount

// washShare is how much of a data colour a filled cell's background
// takes: dark enough for the ground's lines to read on it.
const washShare = 0.42

/**
 * Colours - Every colour the canvas is drawn in
 * @param extra - Colours of the caller's own, for its layers: the tone
 *                of extra[i] is ToneExtra(i)
 * @returns ink - A colour per tone: the view's own, the data set's, the
 *                night's lights, then the caller's
 * @returns ground - A colour per background: the land's shades, a dark
 *                   wash of each data colour, then the land at night
 */
func Colours(extra ...string) (ink, ground []string) {
	ink = append(Palette(), dataset.Palette()...)
	ink = append(ink, LitPalette()...)
	ink = append(ink, extra...)
	ground = ShadePalette()
	for _, hex := range dataset.Palette() {
		ground = append(ground, wash(hex))
	}
	ground = append(ground, NightPalette()...)
	return ink, ground
}

// ToneExtra is the tone of the caller's own colour i (see Colours).
func ToneExtra(i int) Tone { return toneLit(len(LitPalette()) + i) }

// wash darkens a colour toward the view's black: washShare of each
// channel, and a little over. Anything but "#RRGGBB" comes back as it is.
func wash(hex string) string {
	if len(hex) != 7 {
		return hex
	}
	out := []byte("#000000")
	const digits = "0123456789ABCDEF"
	for i := 0; i < 3; i++ {
		v := 0
		for _, c := range []byte(hex[1+2*i : 3+2*i]) {
			v <<= 4
			switch {
			case c >= '0' && c <= '9':
				v |= int(c - '0')
			case c >= 'a' && c <= 'f':
				v |= int(c-'a') + 10
			case c >= 'A' && c <= 'F':
				v |= int(c-'A') + 10
			}
		}
		v = int(float64(v)*washShare + 10)
		out[1+2*i], out[2+2*i] = digits[v>>4&15], digits[v&15]
	}
	return string(out)
}

// overlaid is the data set showing, and what the last picture of it
// cost to work out.
type overlaid struct {
	set    *dataset.Set
	frame  int // which of the set's time steps
	cache  dataset.Cache
	of     *dataset.Set // what the cache is of
	cam    Camera       // the camera and canvas the cache is of
	w, h   int
	places []float32 // per cell, the latitude and longitude it shows
}

/**
 * ShowData - Sets the data set drawn over the ground
 * @param set - The set; nil for none
 * @param frame - Which of its time steps
 */
func (v *View) ShowData(set *dataset.Set, frame int) { v.data.set, v.data.frame = set, frame }

/**
 * layData - Draws the data set over the ground just drawn
 *
 * Fills go into the cells' backgrounds, lines are walked over the ground
 * as paths, and markers and names are put on top as characters. A tone
 * the data palette does not hold is skipped. With no set, nothing is
 * drawn.
 *
 * @param s - The frame's stage, for its canvas and its ground
 */
func (v *View) layData(s *Stage) {
	d := &v.data
	if d.set == nil {
		return
	}
	cv := s.cv
	// The place each cell shows; a cell with no ground drawn in it shows
	// nowhere.
	if cap(d.places) < 2*cv.W*cv.H {
		d.places = make([]float32, 2*cv.W*cv.H)
	}
	d.places = d.places[:2*cv.W*cv.H]
	nowhere := float32(math.NaN())
	for i, sp := range s.g.spot {
		if sp.Lat == 0 && sp.Lon == 0 {
			d.places[2*i] = nowhere
			continue
		}
		d.places[2*i], d.places[2*i+1] = float32(sp.Lat), float32(sp.Lon)
	}
	// Which region a cell falls in is kept while the set, the camera and
	// the canvas's size stay as they are.
	if d.of != d.set || d.cam != v.Cam || d.w != cv.W || d.h != cv.H {
		d.cache, d.of, d.cam, d.w, d.h = dataset.Cache{}, d.set, v.Cam, cv.W, cv.H
	}

	marks := d.set.Trace(dataset.View{
		W: cv.W, H: cv.H, Places: d.places, Fine: true,
		Span: v.Cam.Span / kmPerDegree / float64(cv.W),
		// The engine names a place by its unit vector, y at the pole.
		Point: func(u [3]float64) (x, y int, front bool) {
			lat := math.Asin(math.Max(-1, math.Min(1, u[1]))) * 180 / math.Pi
			lon := math.Atan2(u[2], u[0]) * 180 / math.Pi
			dx, dy, seen := s.spot(lat, lon)
			return dx / 2, dy / 4, seen
		},
	}, d.frame, &d.cache)

	inks := len(dataset.Palette())
	for _, m := range marks {
		if m.Fill && m.Tone > 0 && int(m.Tone) <= inks && m.X >= 0 && m.Y >= 0 && m.X < cv.W && m.Y < cv.H {
			cv.shade[m.Y*cv.W+m.X] = uint8(Shades) + m.Tone
		}
	}
	for _, l := range d.set.Lines(d.frame) {
		if l.Tone > 0 && int(l.Tone) <= inks {
			s.Path(l.Points, ToneData+Tone(l.Tone-1))
		}
	}
	for _, m := range marks {
		if !m.Fill && m.Tone > 0 && int(m.Tone) <= inks {
			cv.Put(m.X, m.Y, m.Glyph, ToneData+Tone(m.Tone-1))
		}
	}
}
