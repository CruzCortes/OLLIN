// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Census
//
// A guess at how many people live where: for /destruction's count of the
// people affected, how much traffic an airport draws, and where an
// outbreak finds people. A toy, and labelled as one wherever it is shown.
//
// OLLIN has one population figure per country and no map of where inside
// a country people live. It does have the night lights. So people are
// placed by light: a quarter-degree cell holds its country's population
// times the cell's share of all the light in that country. Dividing by
// the country's own total is what keeps a brightly lit rich country from
// outweighing a dim, crowded one.
//
// What that gets wrong: people who live without light are missed, bright
// industry counts as people, a lit cell whose centre is in the sea counts
// for nobody, and the country figures are whatever year the map data is.
//
// Working out which country a cell is in, and how much light a country
// has, is done on first need and remembered. The first disaster in a
// large country pays for that country once.
//
// Not safe for concurrent use.

package census

import (
	"math"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/world/sky"
)

// Census places the world's people by its lights.
type Census struct {
	countries []geo.Feature
	lights    *sky.Lights
	world     int64

	home  map[uint32]int16  // lit cell -> index of its country, -1 for none
	light map[int16]float64 // country -> all the light in it
}

/**
 * New - Creates a census
 *
 * @param countries - Country features, with their populations
 * @param lights - The night-lights grid; nil gives a census that knows
 *                 the world's population and nothing else
 * @returns *Census - The census, with nothing looked up yet
 */
func New(countries []geo.Feature, lights *sky.Lights) *Census {
	c := &Census{
		countries: countries, lights: lights,
		home: map[uint32]int16{}, light: map[int16]float64{},
	}
	for i := range countries {
		c.world += countries[i].Pop
	}
	return c
}

// World is the population of the world: the sum of every country's.
func (c *Census) World() int64 { return c.world }

// Toll is what a set of disasters has cost.
type Toll struct {
	Affected int64 // people living where anything was damaged
	Dead     int64 // of those, the ones who did not survive
}

// Patch is a round piece of the Earth to count inside.
type Patch struct {
	Lat, Lon float64
	Degrees  float64 // angular radius
}

/**
 * Count - Counts the people a set of disasters has reached
 *
 * @param patches - Where to look: every damaged place must be inside one
 * @param harm - For a place (degrees): whether anything was damaged
 *               there (out > 0) and what share of its people died
 * @returns Toll - Each person is counted once, however many patches
 *                 overlap where they live
 */
func (c *Census) Count(patches []Patch, harm func(lat, lon float64) (out, dead float64)) Toll {
	if c.lights == nil || harm == nil {
		return Toll{}
	}
	var affected, dead float64
	seen := map[uint32]bool{}
	for _, p := range patches {
		minLat, maxLat, minLon, maxLon := box(p)
		c.lights.Each(minLat, maxLat, minLon, maxLon, func(lat, lon, bright float64, cell uint32) {
			if seen[cell] {
				return
			}
			seen[cell] = true
			out, lost := harm(lat, lon)
			if out <= 0 {
				return
			}
			people := c.people(lat, lon, bright, cell)
			affected += people
			dead += people * lost
		})
	}
	return Toll{Affected: int64(affected + 0.5), Dead: int64(dead + 0.5)}
}

/**
 * Each - Visits every place people live
 *
 * The whole census, a quarter-degree cell at a time: for whatever needs
 * the map of where people are, not a count inside a few patches.
 * The first call looks up the country of every lit cell that has not
 * been asked about yet; the answers are remembered.
 *
 * @param visit - Called with each peopled cell's centre, how many live
 *                there, and its country's position in the list the
 *                census was made with
 */
func (c *Census) Each(visit func(lat, lon, people float64, country int)) {
	if c.lights == nil {
		return
	}
	c.lights.Each(-90, 90, -180, 180, func(lat, lon, bright float64, cell uint32) {
		if n := c.people(lat, lon, bright, cell); n > 0 {
			visit(lat, lon, n, int(c.home[cell]))
		}
	})
}

// people is how many live in one lit cell: its country's population
// times the cell's share of that country's light. 0 for a cell in none.
func (c *Census) people(lat, lon, bright float64, cell uint32) float64 {
	i := c.homeOf(lat, lon, cell)
	if i < 0 {
		return 0
	}
	total := c.lightOf(i)
	if total <= 0 {
		return 0
	}
	return float64(c.countries[i].Pop) * weight(lat, bright) / total
}

// weight is how much a cell's light counts: its brightness times its
// area, which shrinks toward the poles.
func weight(lat, bright float64) float64 {
	return bright * math.Cos(lat*math.Pi/180)
}

// homeOf finds the country a lit cell's centre is in, the first in the
// list that contains it, and remembers it; -1 for none.
func (c *Census) homeOf(lat, lon float64, cell uint32) int16 {
	if i, ok := c.home[cell]; ok {
		return i
	}
	found := int16(-1)
	for i := range c.countries {
		if c.countries[i].Contains(lon, lat) {
			found = int16(i)
			break
		}
	}
	c.home[cell] = found
	return found
}

// lightOf adds up the weight of every lit cell whose home is a country,
// once, and remembers the total.
func (c *Census) lightOf(i int16) float64 {
	if total, ok := c.light[i]; ok {
		return total
	}
	f := &c.countries[i]
	total := 0.0
	c.lights.Each(f.BBox[1], f.BBox[3], f.BBox[0], f.BBox[2], func(lat, lon, bright float64, cell uint32) {
		if c.homeOf(lat, lon, cell) == i {
			total += weight(lat, bright)
		}
	})
	c.light[i] = total
	return total
}

/**
 * box - The latitude and longitude range that holds a patch
 *
 * Count asks about every lit cell in the range; harm decides which of
 * them are really damaged.
 *
 * @param p - The patch
 * @returns minLat, maxLat - Degrees, kept within -90 and 90
 * @returns minLon, maxLon - Degrees; minLon > maxLon when the range
 *                           crosses the antimeridian, and -180, 180 for
 *                           the whole way round
 */
func box(p Patch) (minLat, maxLat, minLon, maxLon float64) {
	minLat, maxLat = math.Max(p.Lat-p.Degrees, -90), math.Min(p.Lat+p.Degrees, 90)
	// Toward the poles a degree of longitude is short: widen to match,
	// and take the whole way round once the patch reaches a pole.
	shrink := math.Cos(math.Max(math.Abs(minLat), math.Abs(maxLat)) * math.Pi / 180)
	if shrink < 0.05 || p.Degrees/shrink >= 180 {
		return minLat, maxLat, -180, 180
	}
	half := p.Degrees / shrink
	minLon, maxLon = p.Lon-half, p.Lon+half
	if minLon < -180 {
		minLon += 360
	}
	if maxLon > 180 {
		maxLon -= 360
	}
	return minLat, maxLat, minLon, maxLon
}
