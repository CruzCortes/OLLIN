// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Data Layer: lines
//
// The lines of a set as places rather than as screen cells, for a
// painter that can draw finer than a cell (the focus view, which draws
// in dots and lays a line over the hills): every path as far as it has
// got, and the rim of every circle. Such a painter asks Trace for a Fine
// view, which leaves these out of the marks, and draws them itself.

package dataset

import "math"

// Line is a line over the ground.
type Line struct {
	Points [][]float64 // the places in order, each {lon, lat}
	Tone   uint8
}

// rimPoints is how many corners a circle's rim is given.
const rimPoints = 96

/**
 * Lines - The set's lines at a time step
 *
 * A path that has reached fewer than two points gives no line. A rim is
 * rimPoints+1 places, the last on the first, and its longitudes are not
 * brought back into -180 to 180.
 *
 * @param frame - Which time step (0 for a still set)
 * @returns []Line - Paths, then circles' rims
 */
func (s *Set) Lines(frame int) []Line {
	var out []Line
	for pi := range s.paths {
		p := &s.paths[pi]
		l := Line{Tone: p.tone}
		for i := range p.pts {
			if int(p.at[i]) > frame {
				break
			}
			lat, lon := placeOf(p.pts[i])
			l.Points = append(l.Points, []float64{lon, lat})
		}
		if len(l.Points) > 1 {
			out = append(out, l)
		}
	}
	for ci := range s.circles {
		k := &s.circles[ci]
		if !s.shows(k.frame, frame) {
			continue
		}
		l := Line{Tone: k.tone, Points: make([][]float64, 0, rimPoints+1)}
		sinLat, cosLat := math.Sincos(k.lat * math.Pi / 180)
		sinR, cosR := math.Sincos(k.radius)
		for i := 0; i <= rimPoints; i++ {
			// The place a radius away, on each bearing in turn.
			sinB, cosB := math.Sincos(2 * math.Pi * float64(i) / rimPoints)
			lat := math.Asin(sinLat*cosR + cosLat*sinR*cosB)
			lon := k.lon*math.Pi/180 + math.Atan2(sinB*sinR*cosLat, cosR-sinLat*math.Sin(lat))
			l.Points = append(l.Points, []float64{lon * 180 / math.Pi, lat * 180 / math.Pi})
		}
		out = append(out, l)
	}
	return out
}

// placeOf is the latitude and longitude of a unit vector (geo.UnitVector's
// inverse).
func placeOf(v [3]float64) (lat, lon float64) {
	return math.Asin(math.Max(-1, math.Min(1, v[1]))) * 180 / math.Pi, math.Atan2(v[2], v[0]) * 180 / math.Pi
}
