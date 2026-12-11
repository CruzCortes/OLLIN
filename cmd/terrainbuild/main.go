// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Terrain Build Tool
//
// Cuts the ground the focus view (/focus) stands on out of NOAA's ETOPO
// 2022 relief model: res/data/terrain/terrain.bin, read by
// internal/world/terrain, whose header gives the file format.
//
// The source is the same 60 arc-second file cmd/depthbuild reads (about
// 1.9 km per pixel; `make depth-fetch` downloads it; CC0 1.0, cite
// doi:10.25921/fd45-gt74). In a region cut at full detail every source
// pixel becomes one cell, its height rounded to a metre, and anything
// under sea level is written as sea. A region cut coarser (every = 2)
// averages each block of pixels into one cell: the land's mean height,
// or sea where less than half the block is land.
//
// The regions are the United States at full detail, and under them the
// whole world at half of it. Where regions overlap, the first listed is
// the one read. To have a country finer, add a region for it and re-run;
// a finer source (ETOPO also comes at 30 and 15 arc-seconds) needs
// nothing changed here but srcPath, and makes the file four or sixteen
// times the size.
//
// Over those lie the fine regions (New York), far finer than ETOPO has:
// cut from the USGS 3D Elevation Program's one arc-second model (about
// 30 m; public domain; one file per square degree, see fine.go). Those
// files are large and are not kept: give their folder with -usgs=<dir>
// to cut the fine regions afresh; without it they are carried over from
// the terrain file there already is.
//
// Nothing here touches the network.
//
// Run from the repo root:  go run ./cmd/terrainbuild   (or: make terrain)
//                          go run ./cmd/terrainbuild -usgs=<dir>

package main

import (
	"flag"
	"fmt"
	"math"
	"os"

	"github.com/CruzCortes/OLLIN/internal/etopo"
	"github.com/CruzCortes/OLLIN/internal/world/terrain"
)

// srcPath is the relief model read; outPath is the terrain file written.
const (
	srcPath = "res/data/source/etopo/ETOPO_2022_v1_60s_N90W180_surface.tif"
	outPath = "res/data/terrain/terrain.bin"
)

// region is a rectangle to cut, in whole degrees, and how many source
// pixels across go into one cell.
type region struct {
	name                     string
	north, west, south, east int
	every                    int
}

// regions are cut in this order; where two overlap, the first is read.
var regions = []region{
	{"the lower 48 states", 50, -125, 24, -66, 1},
	{"Alaska", 72, -170, 51, -129, 1},
	{"Hawaii", 23, -161, 18, -154, 1},
	{"Puerto Rico", 19, -68, 17, -65, 1},
	{"the world", 90, -180, -90, 180, 2},
}

/**
 * main - Builds the terrain file and reports what it holds
 */
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "terrainbuild:", err)
		os.Exit(1)
	}
}

/**
 * run - Cuts every region from the relief model and writes the terrain file
 *
 * The fine regions come first in the file (see fineTiles; the -usgs flag
 * says where their source is). One line per tile is printed, then the
 * file's size.
 *
 * @returns error - When a source cannot be read or does not fit the
 *                  regions, or the file cannot be written
 */
func run() error {
	usgs := flag.String("usgs", "", "folder of USGS one arc-second files, to cut the fine regions afresh")
	flag.Parse()
	fine, err := fineTiles(*usgs)
	if err != nil {
		return err
	}

	f, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open source (run `make depth-fetch` first): %w", err)
	}
	defer f.Close()
	src, err := etopo.Open(f)
	if err != nil {
		return fmt.Errorf("%s: %w", srcPath, err)
	}
	if src.W%360 != 0 || src.H != src.W/2 {
		return fmt.Errorf("source is %dx%d, not a whole number of pixels per degree", src.W, src.H)
	}
	per := src.W / 360

	// cut is a region as a rectangle of source pixels. sum and land are,
	// per cell, the heights of its land pixels added up and how many of
	// them there are.
	type cut struct {
		x0, y0, w, h, every int
		sum                 []float32
		land                []uint8
	}
	tiles := make([]terrain.Tile, len(regions))
	cuts := make([]cut, len(regions))
	for i, r := range regions {
		if per%r.every != 0 {
			return fmt.Errorf("%s: %d source pixels per degree do not divide by %d", r.name, per, r.every)
		}
		tiles[i] = terrain.Tile{
			North: float64(r.north), West: float64(r.west), PerDegree: per / r.every,
			W: (r.east - r.west) * per / r.every, H: (r.north - r.south) * per / r.every,
		}
		n := tiles[i].W * tiles[i].H
		tiles[i].Metres = make([]int16, n)
		cuts[i] = cut{
			x0: (r.west + 180) * per, y0: (90 - r.north) * per,
			w: (r.east - r.west) * per, h: (r.north - r.south) * per, every: r.every,
			sum: make([]float32, n), land: make([]uint8, n),
		}
	}

	err = src.EachTile(func(x0, y0 int, elev []float32) {
		for i := range tiles {
			t, c := &tiles[i], &cuts[i]
			fromX, toX := max(x0, c.x0), min(x0+src.TileW, c.x0+c.w, src.W)
			fromY, toY := max(y0, c.y0), min(y0+src.TileH, c.y0+c.h, src.H)
			for y := fromY; y < toY; y++ {
				for x := fromX; x < toX; x++ {
					e := elev[(y-y0)*src.TileW+(x-x0)]
					if e == e && e >= 0 { // not NaN, and not under the sea
						cell := (y-c.y0)/c.every*t.W + (x-c.x0)/c.every
						c.sum[cell] += e
						c.land[cell]++
					}
				}
			}
		}
	})
	if err != nil {
		return err
	}
	for i := range tiles {
		c := &cuts[i]
		for cell, n := range c.land {
			m := int16(terrain.Sea)
			if int(n)*2 >= c.every*c.every {
				m = int16(math.Min(math.Round(float64(c.sum[cell])/float64(n)), math.MaxInt16))
			}
			tiles[i].Metres[cell] = m
		}
	}

	// The fine regions first: where tiles overlap the first is read.
	tiles = append(fine, tiles...)
	out, err := terrain.Encode(terrain.New(tiles...))
	if err != nil {
		return err
	}
	if err := os.WriteFile(outPath, out, 0o644); err != nil {
		return err
	}
	names := make([]string, 0, len(tiles))
	for _, r := range fineRegions {
		names = append(names, r.name)
	}
	for _, r := range regions {
		names = append(names, r.name)
	}
	for i, name := range names {
		t := &tiles[i]
		land, top := 0, int16(0)
		for _, m := range t.Metres {
			if m >= 0 {
				land++
			}
			top = max(top, m)
		}
		fmt.Printf("  %-20s %5dx%-5d  %4.1f%% land, highest %d m\n",
			name, t.W, t.H, 100*float64(land)/float64(len(t.Metres)), top)
	}
	fmt.Printf("wrote %s: %d tiles, %d bytes\n", outPath, len(tiles), len(out))
	return nil
}
