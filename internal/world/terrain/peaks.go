// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Peaks
//
// Finds the high points of a piece of ground: the cells that stand above
// everything around them. They are what the focus view pins as peaks.
//
// The search is made on a grid coarse enough for the area to be about
// peakGrid cells across, in every tile that meets the area, so a wide
// area is searched in averaged cells and a narrow one in the tile's own.
//
// A peak's height is its cell's, or the finest ground at the cell's
// centre when that is higher: at best the average of about 1.8 km of
// ground in the United States, not the summit. Mount Elbert is 4,401 m;
// its cell here is near 4,100. Nothing in the data names a peak, so they
// have heights and no names.

package terrain

import (
	"math"
	"sort"
)

// Peak is a high point: the centre of its cell, and its height.
type Peak struct {
	Lat, Lon float64
	Metres   int
}

const (
	// peakGrid is the most cells across (or down, if that is more) the
	// search is made at: the ground is looked at coarsely enough to be no
	// more than that, for as long as the tile has a coarser grid.
	peakGrid = 220
	// peakReach is how many cells each way a peak must stand above: the
	// square of 2*peakReach+1 cells a side around it.
	peakReach = 3
	// peakApart is the least distance between two peaks, as a share of
	// the area's width in degrees of longitude.
	peakApart = 0.09
)

/**
 * Peaks - The highest points in a rectangle of the world
 *
 * A peak is a cell above sea level that no cell within peakReach of it
 * stands above; of equal cells the first met, going east then south, is
 * the peak. Cells past the tile's edge are not looked at, and neither
 * is ground on the far side of the date line: west must be less than
 * east, both within -180 to 180. Distances between peaks are measured
 * in degrees, latitude and longitude alike.
 *
 * @param south, north, west, east - The rectangle, degrees
 * @param most - How many to return at the most
 * @returns []Peak - The highest first, none nearer another than peakApart
 */
func (t *Terrain) Peaks(south, north, west, east float64, most int) []Peak {
	var found []Peak
	for i := range t.Tiles() {
		tile := &t.tiles[i]
		if tile.South() > north || tile.North < south || tile.West > east || tile.East() < west {
			continue
		}
		// The finest grid on which the rectangle is at most peakGrid across.
		per := float64(tile.PerDegree)
		level := 0
		for ; level < tile.depth && math.Max(east-west, north-south)*per > peakGrid; level++ {
			per /= 2
		}
		w, h := side(tile.W, level), side(tile.H, level)
		x0 := max(int((west-tile.West)*per), 0)
		x1 := min(int((east-tile.West)*per)+1, w)
		y0 := max(int((tile.North-north)*per), 0)
		y1 := min(int((tile.North-south)*per)+1, h)
		for y := y0; y < y1; y++ {
		cells:
			for x := x0; x < x1; x++ {
				m := tile.cell(level, x, y)
				if m <= 0 {
					continue
				}
				for dy := -peakReach; dy <= peakReach; dy++ {
					for dx := -peakReach; dx <= peakReach; dx++ {
						nx, ny := x+dx, y+dy
						if nx < 0 || ny < 0 || nx >= w || ny >= h || (dx == 0 && dy == 0) {
							continue
						}
						// A tie goes to the cell met first.
						if n := tile.cell(level, nx, ny); n > m || (n == m && (dy < 0 || (dy == 0 && dx < 0))) {
							continue cells
						}
					}
				}
				lat := tile.North - (float64(y)+0.5)/per
				lon := tile.West + (float64(x)+0.5)/per
				// Its height is the finest ground at its centre, when that is
				// higher than the coarse cell.
				top := int(m)
				if fine, _, ok := t.Height(lat, lon, 0); ok {
					top = max(top, int(fine))
				}
				found = append(found, Peak{Lat: lat, Lon: lon, Metres: top})
			}
		}
	}
	sort.SliceStable(found, func(a, b int) bool { return found[a].Metres > found[b].Metres })

	apart := (east - west) * peakApart
	var out []Peak
	for _, p := range found {
		if len(out) >= most {
			break
		}
		near := false
		for _, q := range out {
			if math.Hypot(p.Lon-q.Lon, p.Lat-q.Lat) < apart {
				near = true
				break
			}
		}
		if !near {
			out = append(out, p)
		}
	}
	return out
}
