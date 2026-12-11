// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Terrain Build Tool: fine regions
//
// The places cut far finer than the rest, for the look of a city from
// close up: a shore of 2 km cells cannot draw Manhattan.
//
// The source is the USGS 3D Elevation Program's one arc-second model
// (public domain), one LZW-packed TIFF per square degree, named for its
// north-west corner:
//
//   https://prd-tnm.s3.amazonaws.com/StagedProducts/Elevation/1/TIFF/current/n41w074/USGS_1_n41w074.tif
//
// Each cell is the mean of the land pixels in it. The model has no sea
// floor: water is flattened to zero or just under it, so a pixel at or
// below zero is water (as is one of 9000 m or more, higher than any
// ground), and a cell is sea where less than half of it is land.

package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/CruzCortes/OLLIN/internal/etopo"
	"github.com/CruzCortes/OLLIN/internal/world/terrain"
)

// fineRegion is a rectangle to cut from the USGS files, in degrees (a
// whole number of cells each way), and the files it lies in.
type fineRegion struct {
	name                     string
	north, west, south, east float64
	perDegree                int // cells per degree; 1200 is three arc-seconds, about 90 m
	files                    []string
}

// fineRegions are the places cut from the USGS files.
var fineRegions = []fineRegion{
	{"New York", 41.0, -74.3, 40.4, -73.6, 1200, []string{"USGS_1_n41w074.tif", "USGS_1_n41w075.tif"}},
}

/**
 * fineTiles - The fine regions as tiles
 *
 * A region is carried over only from a tile with the same corner, cells
 * per degree and size; a region the old file does not hold is an error.
 *
 * @param dir - Folder holding the USGS files; "" carries the tiles over
 *              from the terrain file already built
 * @returns []terrain.Tile - One tile per fine region, in the order listed
 * @returns error - When a source file or the old terrain file cannot be
 *                  read, or does not hold a region
 */
func fineTiles(dir string) ([]terrain.Tile, error) {
	var old *terrain.Terrain
	if dir == "" {
		data, err := os.ReadFile(outPath)
		if err == nil {
			old, err = terrain.Load(data)
		}
		if err != nil {
			return nil, fmt.Errorf("no -usgs=<dir> given and no terrain file to carry the fine regions over from: %w", err)
		}
	}
	tiles := make([]terrain.Tile, 0, len(fineRegions))
	for _, r := range fineRegions {
		per := float64(r.perDegree)
		// The corner goes through float32, as the file stores it, so it
		// compares equal to the corner of a tile read back.
		t := terrain.Tile{
			North: float64(float32(r.north)), West: float64(float32(r.west)), PerDegree: r.perDegree,
			W: int(math.Round((r.east - r.west) * per)), H: int(math.Round((r.north - r.south) * per)),
		}
		if old != nil {
			kept := false
			for _, o := range old.Tiles() {
				if o.North == t.North && o.West == t.West && o.PerDegree == t.PerDegree && o.W == t.W && o.H == t.H {
					t.Metres, kept = o.Cells(), true
				}
			}
			if !kept {
				return nil, fmt.Errorf("%s is not in %s: cut it with -usgs=<dir>", r.name, outPath)
			}
			tiles = append(tiles, t)
			continue
		}

		sum := make([]float64, t.W*t.H)
		land := make([]uint16, t.W*t.H)
		all := make([]uint16, t.W*t.H)
		for _, name := range r.files {
			if err := addFine(filepath.Join(dir, name), r, &t, sum, land, all); err != nil {
				return nil, err
			}
		}
		t.Metres = make([]int16, t.W*t.H)
		for i := range t.Metres {
			if all[i] == 0 {
				return nil, fmt.Errorf("%s: the files do not cover it", r.name)
			}
			t.Metres[i] = terrain.Sea
			if land[i]*2 >= all[i] {
				t.Metres[i] = int16(math.Round(sum[i] / float64(land[i])))
			}
		}
		tiles = append(tiles, t)
	}
	return tiles, nil
}

/**
 * addFine - Adds one file's pixels to the cells of a region they fall in
 * @param path - The USGS file
 * @param r - The region being cut
 * @param t - The region's tile, for its size in cells
 * @param sum - Per cell, the heights of its land pixels added up
 * @param land - Per cell, how many of its pixels are land
 * @param all - Per cell, how many pixels fell in it
 * @returns error - When the file cannot be read, or does not say where
 *                  on the Earth it is
 */
func addFine(path string, r fineRegion, t *terrain.Tile, sum []float64, land, all []uint16) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	src, err := etopo.Open(f)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if src.PerDegree == 0 {
		return fmt.Errorf("%s: does not say where on the Earth it is", path)
	}
	per := float64(r.perDegree)
	return src.EachTile(func(x0, y0 int, elev []float32) {
		for y := 0; y < src.TileH && y0+y < src.H; y++ {
			cy := int(math.Floor((r.north - (src.North - (float64(y0+y)+0.5)/src.PerDegree)) * per))
			if cy < 0 || cy >= t.H {
				continue
			}
			for x := 0; x < src.TileW && x0+x < src.W; x++ {
				cx := int(math.Floor((src.West + (float64(x0+x)+0.5)/src.PerDegree - r.west) * per))
				if cx < 0 || cx >= t.W {
					continue
				}
				cell := cy*t.W + cx
				all[cell]++
				if e := float64(elev[y*src.TileW+x]); e > 0 && e < 9000 {
					sum[cell] += e
					land[cell]++
				}
			}
		}
	})
}
