// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Night Lights Grid
//
// The brightness of the Earth's surface at night, from the grid that
// cmd/lightsbuild produces out of NASA's Black Marble image (see that file
// for the format). Loaded once at startup from the embedded bytes.
//
// One terminal cell covers very different amounts of ground depending on
// zoom: about 3 degrees at zoom 1, about a tenth of a degree at zoom 20
// (on a screen some 40 rows tall). Reading one grid point-by-point would be wrong at both ends: too
// fine a grid skips most cities from far away and shimmers as the globe
// turns; too coarse a grid shows up close as blocks, each grid cell
// smeared over several screen cells. So the lights are a PYRAMID of
// levels, each half the resolution of the one before, and Sample reads
// the level whose cells match what one screen cell covers.
//
// The pyramid comes from two files. The base grid (0.25 degrees) and
// everything coarser is what the world looks like from far away. The
// detail grid (0.0625 degrees, about 7 km) adds two finer levels on top
// for zooming in: enough to tell a city's core from its suburbs. The
// detail is optional (AddDetail); without it the pyramid simply stops at
// the base grid.

package sky

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"math"
)

// level is one resolution of the pyramid.
type level struct {
	w, h int
	mean []uint8 // average brightness of the ground the cell covers
	peak []uint8 // brightest spot inside the cell
}

// Lights is the night-lights brightness pyramid.
type Lights struct {
	levels  []level // levels[0] is the finest
	baseDeg float64 // degrees per cell at level 0
}

// peakShare is how much a cell's brightest spot counts against its average
// when the two are combined. Enough that a lone city still shows from far
// away, not so much that one town lights a whole 4-degree cell.
const peakShare = 0.12

/**
 * LoadLights - Decodes the embedded grid and builds the pyramid
 *
 * @param data - Contents of res/data/sky/lights.bin
 * @returns *Lights - The pyramid; nil on error
 * @returns error - For a corrupt file
 */
func LoadLights(data []byte) (*Lights, error) {
	cells, w, h, err := decodeGrid(data)
	if err != nil {
		return nil, err
	}

	l := &Lights{baseDeg: 360 / float64(w)}
	l.levels = append(l.levels, level{w: w, h: h, mean: cells, peak: cells})

	// Halve until a cell is 4 degrees or more. A screen cell that covers
	// more ground than that reads this coarsest level (see Sample).
	for {
		prev := l.levels[len(l.levels)-1]
		if prev.w%2 != 0 || prev.h%2 != 0 || 360/float64(prev.w) >= 4 {
			break
		}
		l.levels = append(l.levels, halve(prev))
	}
	return l, nil
}

/**
 * AddDetail - Extends the pyramid downward with a finer grid
 *
 * The finer grid must be the current finest level doubled a whole number
 * of times (twice, four times... as wide and as tall), so that its levels
 * line up with the ones already there. The levels between it and the
 * current finest are built by halving it; the levels already loaded are
 * kept exactly as they are, so nothing changes at the zooms they serve.
 *
 * @param data - Contents of res/data/sky/lights_detail.bin
 * @returns error - For a corrupt file or a grid that does not line up; the
 *                  pyramid is left untouched in that case
 */
func (l *Lights) AddDetail(data []byte) error {
	cells, w, h, err := decodeGrid(data)
	if err != nil {
		return err
	}
	base := l.levels[0]

	fine := []level{{w: w, h: h, mean: cells, peak: cells}}
	for {
		last := fine[len(fine)-1]
		if last.w == base.w*2 && last.h == base.h*2 {
			break
		}
		if last.w <= base.w*2 || last.w%2 != 0 || last.h%2 != 0 {
			return errors.New("lights: detail grid does not line up with the base grid")
		}
		fine = append(fine, halve(last))
	}

	l.levels = append(fine, l.levels...)
	l.baseDeg = 360 / float64(w)
	return nil
}

// countDeg is the cell size Each walks: the base grid's quarter degree,
// fine enough to place people and coarse enough to walk a continent.
const countDeg = 0.25

/**
 * Each - Visits every lit cell in a box of the Earth
 *
 * For counting rather than drawing: it always walks the same level of the
 * pyramid (a quarter of a degree a cell), whatever the zoom, so sums taken
 * at different times can be compared.
 *
 * The box is rounded outward to whole cells and may take in one more row
 * to the south and one more column to the east, so a visited cell's
 * centre can lie just outside it. A caller that needs the exact edge must
 * test the centre it is given.
 *
 * @param minLat, maxLat - Degrees, south to north
 * @param minLon, maxLon - Degrees, west to east; minLon > maxLon means the
 *                         box crosses the antimeridian, and a box 360 or
 *                         more wide is the whole way round
 * @param visit - Called with each lit cell's centre, its average
 *                brightness (0..1] and its stable identity
 */
func (l *Lights) Each(minLat, maxLat, minLon, maxLon float64, visit func(lat, lon, bright float64, cell uint32)) {
	k := len(l.levels) - 1
	for i, lv := range l.levels {
		if 360/float64(lv.w) >= countDeg {
			k = i
			break
		}
	}
	lv := l.levels[k]
	deg := 360 / float64(lv.w)

	y0 := max(int((90-maxLat)/deg), 0)
	y1 := min(int((90-minLat)/deg), lv.h-1)
	x0 := int(math.Floor((minLon + 180) / deg))
	span := int(math.Ceil((maxLon-minLon)/deg)) + 1
	if maxLon < minLon {
		span = int(math.Ceil((maxLon+360-minLon)/deg)) + 1
	}
	span = min(span, lv.w)

	for y := y0; y <= y1; y++ {
		lat := 90 - (float64(y)+0.5)*deg
		for n := 0; n < span; n++ {
			x := ((x0+n)%lv.w + lv.w) % lv.w
			i := y*lv.w + x
			if lv.mean[i] == 0 {
				continue
			}
			visit(lat, (float64(x)+0.5)*deg-180, float64(lv.mean[i])/255, uint32(k)<<28|uint32(i))
		}
	}
}

// decodeGrid reads one GLT1 file: the brightness of every cell, row by row.
func decodeGrid(data []byte) (cells []uint8, w, h int, err error) {
	if len(data) < 8 || string(data[:4]) != "GLT1" {
		return nil, 0, 0, errors.New("lights: not a GLT1 file")
	}
	w = int(binary.LittleEndian.Uint16(data[4:6]))
	h = int(binary.LittleEndian.Uint16(data[6:8]))

	zr, err := gzip.NewReader(bytes.NewReader(data[8:]))
	if err != nil {
		return nil, 0, 0, err
	}
	cells, err = io.ReadAll(zr)
	if err != nil {
		return nil, 0, 0, err
	}
	if w == 0 || h == 0 || len(cells) != w*h {
		return nil, 0, 0, errors.New("lights: size does not match header")
	}
	return cells, w, h, nil
}

// halve merges each 2x2 block of a level into one cell.
func halve(p level) level {
	n := level{w: p.w / 2, h: p.h / 2}
	n.mean = make([]uint8, n.w*n.h)
	n.peak = make([]uint8, n.w*n.h)
	for y := 0; y < n.h; y++ {
		for x := 0; x < n.w; x++ {
			i0 := (2*y)*p.w + 2*x
			i1 := i0 + p.w
			sum := int(p.mean[i0]) + int(p.mean[i0+1]) + int(p.mean[i1]) + int(p.mean[i1+1])
			peak := max(p.peak[i0], p.peak[i0+1], p.peak[i1], p.peak[i1+1])
			n.mean[y*n.w+x] = uint8((sum + 2) / 4)
			n.peak[y*n.w+x] = peak
		}
	}
	return n
}

/**
 * Sample - Brightness of the ground under one screen cell
 *
 * Reads the pyramid level whose cells are nearest in size to degPerCell
 * and returns that cell's average, raised by peakShare of the way towards
 * its brightest spot.
 *
 * @param lat, lon - Centre of the screen cell, degrees
 * @param degPerCell - How many degrees of ground one screen cell spans
 * @returns brightness - 0 (dark) to 1 (brightest city core)
 * @returns cell - Stable identity of the grid cell that was read. It stays
 *                 the same as the globe rotates, so anything seeded from it
 *                 (the sparkle) stays attached to its place on Earth.
 */
func (l *Lights) Sample(lat, lon, degPerCell float64) (brightness float64, cell uint32) {
	k := 0
	if degPerCell > l.baseDeg {
		k = int(math.Round(math.Log2(degPerCell / l.baseDeg)))
	}
	if k >= len(l.levels) {
		k = len(l.levels) - 1
	}
	lv := l.levels[k]

	x := int((lon + 180) / 360 * float64(lv.w))
	y := int((90 - lat) / 180 * float64(lv.h))
	x = ((x % lv.w) + lv.w) % lv.w // wrap the antimeridian
	if y < 0 {
		y = 0
	}
	if y >= lv.h {
		y = lv.h - 1
	}

	i := y*lv.w + x
	mean, peak := float64(lv.mean[i])/255, float64(lv.peak[i])/255
	return mean + (peak-mean)*peakShare, uint32(k)<<28 | uint32(i)
}
