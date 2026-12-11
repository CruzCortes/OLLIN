// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Outbreak: The Peopled Grid
//
// Where the world's people are, as an outbreak needs it: the Earth cut
// into one-degree cells (about 110 km at the equator), each with the
// number of people living in it and the country most of them belong to.
// Only cells with people in them are kept: under nine thousand of the
// 64,800.
//
// An outbreak works on these counts, never on single people: a cell of
// nineteen million costs the same to simulate as a cell of nine hundred.
//
// The grid does not know where its figures come from. It is handed a
// walk over the peopled places (OLLIN gives it its census); anything that
// can say "this many people live here" will do.
//
// Read-only once made.

package outbreak

import "math"

const (
	cellDeg = 1.0 // degrees a cell is wide and high
	cols    = 360
	rows    = 180
)

// Grid is the peopled cells of the Earth.
type Grid struct {
	index   []int32   // row*cols+col -> position in the lists below, -1 for an empty cell
	people  []float64 // who lives in each cell
	country []int32   // the country most of them belong to; -1 for none
	spot    []int32   // each cell's row*cols+col
	world   float64
}

// Walk visits every place people live: its position in degrees, how many
// live there, and a number for their country (below zero for none).
type Walk func(visit func(lat, lon, people float64, country int))

/**
 * NewGrid - Counts the world's people into cells
 *
 * A place with no people, or a count or position that is not a number,
 * is left out. A cell's country is the one with the most of its people;
 * when two tie, the one with the lower number.
 *
 * @param walk - Every place people live
 * @returns *Grid - The peopled cells
 */
func NewGrid(walk Walk) *Grid {
	g := &Grid{index: make([]int32, rows*cols)}
	for i := range g.index {
		g.index[i] = -1
	}
	// Who a cell's people mostly belong to: the country with the most of
	// them in it.
	share := map[int32]map[int]float64{}
	walk(func(lat, lon, people float64, country int) {
		if !(people > 0) || math.IsInf(people, 0) || math.IsNaN(lat) || math.IsNaN(lon) {
			return
		}
		at := spotOf(lat, lon)
		c := g.index[at]
		if c < 0 {
			c = int32(len(g.people))
			g.index[at] = c
			g.people = append(g.people, 0)
			g.country = append(g.country, -1)
			g.spot = append(g.spot, int32(at))
			share[c] = map[int]float64{}
		}
		g.people[c] += people
		g.world += people
		if country >= 0 {
			share[c][country] += people
		}
	})
	for c, by := range share {
		most := 0.0
		for country, n := range by {
			if n > most || (n == most && int32(country) < g.country[c]) {
				most, g.country[c] = n, int32(country)
			}
		}
	}
	return g
}

// spotOf is the cell a place falls in, as row*cols+col: rows run south
// from the north pole, columns east from longitude -180.
func spotOf(lat, lon float64) int {
	row := min(max(int(math.Floor((90-lat)/cellDeg)), 0), rows-1)
	col := int(math.Floor((lon+180)/cellDeg)) % cols
	if col < 0 {
		col += cols
	}
	return row*cols + col
}

// Cells is how many cells have people in them.
func (g *Grid) Cells() int { return len(g.people) }

// at is the peopled cell a place falls in; -1 when nobody lives there.
func (g *Grid) at(lat, lon float64) int32 { return g.index[spotOf(lat, lon)] }

// around visits the peopled cells within `reach` cells of one spot, the
// spot's own cell included. East and west wrap round the Earth.
func (g *Grid) around(spot int32, reach int, visit func(c int32)) {
	row, col := int(spot)/cols, int(spot)%cols
	for dr := -reach; dr <= reach; dr++ {
		r := row + dr
		if r < 0 || r >= rows {
			continue
		}
		for dc := -reach; dc <= reach; dc++ {
			if c := g.index[r*cols+((col+dc)%cols+cols)%cols]; c >= 0 {
				visit(c)
			}
		}
	}
}

// closest is the peopled cell nearest a place: its own cell if anybody
// lives there, else the most peopled of the cells one step out, then two,
// as far as `reach`; -1 when nobody lives that near.
func (g *Grid) closest(lat, lon float64, reach int) int32 {
	for r := 0; r <= reach; r++ {
		if c := g.nearest(lat, lon, r); c >= 0 {
			return c
		}
	}
	return -1
}

// nearest is the most peopled cell within `reach` cells of a place; -1
// when nobody lives that near.
func (g *Grid) nearest(lat, lon float64, reach int) int32 {
	best := int32(-1)
	g.around(int32(spotOf(lat, lon)), reach, func(c int32) {
		if best < 0 || g.people[c] > g.people[best] {
			best = c
		}
	})
	return best
}

// centre is the middle of a cell, in degrees.
func (g *Grid) centre(c int32) (lat, lon float64) {
	spot := int(g.spot[c])
	return 90 - (float64(spot/cols)+0.5)*cellDeg, (float64(spot%cols)+0.5)*cellDeg - 180
}
