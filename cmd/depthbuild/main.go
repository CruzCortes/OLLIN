// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Depth Build Tool
//
// Preprocesses NOAA's ETOPO 2022 global relief model into two compact
// grids: the ocean depths that /destruction's tsunamis travel over, and
// the land heights that /world=elevation draws. The source is the 60
// arc-second "ice surface" GeoTIFF (21600x10800, about 1.9 km per pixel,
// 466 MB; CC0 1.0 per its NOAA metadata record; cite
// doi:10.25921/fd45-gt74). Both grids are written in one pass:
//
//   res/data/ocean/depth.bin
//       0.5 degrees per cell (720x360), two bytes a cell: 0 = land,
//       otherwise the sea's depth in metres. Read by internal/world/ocean.
//   res/data/relief/elevation.bin
//       0.25 degrees per cell (1440x720), one byte a cell: 0 = sea,
//       otherwise the land's height (see "The elevation grid" below).
//       Read by internal/world/relief.
//
// The ice-surface version is used, not the bedrock one: under the ice,
// much of Antarctica and Greenland lies below sea level and would read as
// ocean.
//
// A cell is SEA when at least half of the source pixels in it are below
// sea level. Its depth is not the plain average. A tsunami's speed is
// sqrt(g * depth), so the time to cross a cell is governed by the average
// of 1/sqrt(depth): shallow water delays a wave far more than deep water
// hurries it. The depth stored is the one that gives that same crossing
// time, which is what keeps arrival times right on a grid this coarse.
// Water shallower than shoalFloor counts as shoalFloor deep, so a pixel of
// tidal flat cannot stop the wave altogether.
//
// The elevation grid. A cell is LAND when at least half of its source
// pixels are at or above sea level, and its height is the average of
// those pixels. The relief model does not say what is water, though, and
// some land lies below sea level: Dutch polders, the shores of the
// Caspian, Death Valley. So a cell that fails that test is still land,
// at height 0, when its middle is inside a country's outline
// (res/data/borders/countries.ndjson, the same outlines the globe draws)
// and its average is no deeper than lowLand. That depth keeps real sea
// out where an outline is drawn generously across a bay.
//
// One byte holds a cell's height (relief.Code): code = 1 + round(254 *
// sqrt(height / 8850)), so the steps are a few metres wide on the plains,
// where a few metres matter, and seventy wide among the highest peaks.
//
// To refresh the data: replace the source file and re-run. Nothing here
// touches the network; `make depth-fetch` does the download.
//
// Run from the repo root:  go run ./cmd/depthbuild   (or: make depth)
//
// The depth file (little-endian):
//   "GDP1"            4-byte magic
//   uint16 width      cells per row    (west -> east, starting at 180°W)
//   uint16 height     rows             (north -> south, starting at 90°N)
//   gzip(width*height uint16)          0 = land, else depth in metres
//
// The elevation file:
//   "GEL1"            4-byte magic
//   uint16 width, uint16 height        as for the depth grid
//   gzip(width*height bytes)           0 = sea, else the code above
//
// The source is read by internal/etopo.

package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"math"
	"os"

	"github.com/CruzCortes/OLLIN/internal/etopo"
	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/world/relief"
	"github.com/CruzCortes/OLLIN/res"
)

const (
	// srcPath is the relief model read; outPath is the depth grid written.
	srcPath = "res/data/source/etopo/ETOPO_2022_v1_60s_N90W180_surface.tif"
	outPath = "res/data/ocean/depth.bin"

	outW, outH = 720, 360 // 0.5 degrees per cell

	shoalFloor = 10.0 // metres: the least depth a wet pixel counts as
	seaShare   = 0.5  // share of wet pixels that makes a cell sea

	elevPath     = "res/data/relief/elevation.bin"
	elevW, elevH = 1440, 720 // 0.25 degrees per cell

	// lowLand is the lowest average height, in metres, a cell inside a
	// country may have and still be land.
	lowLand = -50.0
)

/**
 * main - Builds both grids and reports what they hold
 */
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "depthbuild:", err)
		os.Exit(1)
	}
}

/**
 * run - Reads the relief model once and writes the depth and elevation grids
 *
 * @returns error - When the source cannot be read or is not a whole
 *                  multiple of both grids, or a file cannot be written
 */
func run() error {
	f, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open source (run `make depth-fetch` first): %w", err)
	}
	defer f.Close()

	t, err := etopo.Open(f)
	if err != nil {
		return fmt.Errorf("%s: %w", srcPath, err)
	}
	if t.W%outW != 0 || t.H%outH != 0 {
		return fmt.Errorf("source is %dx%d, not a whole multiple of %dx%d", t.W, t.H, outW, outH)
	}
	fx, fy := t.W/outW, t.H/outH
	if t.W%elevW != 0 || t.H%elevH != 0 {
		return fmt.Errorf("source is %dx%d, not a whole multiple of %dx%d", t.W, t.H, elevW, elevH)
	}
	ex, ey := t.W/elevW, t.H/elevH

	// Per elevation cell: how many source pixels are dry, the sum of their
	// heights, and the sum of every pixel, wet or dry.
	dry := make([]uint32, elevW*elevH)
	high := make([]float64, elevW*elevH)
	whole := make([]float64, elevW*elevH)

	// Per depth cell: how many source pixels are wet, and the sum of
	// 1/sqrt(depth) over them.
	wet := make([]uint32, outW*outH)
	slow := make([]float64, outW*outH)

	err = t.EachTile(func(x0, y0 int, elev []float32) {
		for ty := 0; ty < t.TileH; ty++ {
			y := y0 + ty
			if y >= t.H {
				break
			}
			row := (y / fy) * outW
			for tx := 0; tx < t.TileW; tx++ {
				x := x0 + tx
				if x >= t.W {
					break
				}
				e := float64(elev[ty*t.TileW+tx])
				if j := (y/ey)*elevW + x/ex; !math.IsNaN(e) {
					whole[j] += e
					if e >= 0 {
						dry[j]++
						high[j] += e
					}
				}
				if e >= 0 || math.IsNaN(e) {
					continue
				}
				i := row + x/fx
				wet[i]++
				slow[i] += 1 / math.Sqrt(math.Max(-e, shoalFloor))
			}
		}
	})
	if err != nil {
		return err
	}

	cells := make([]byte, outW*outH*2)
	sea, deepest := 0, 0.0
	for i := range wet {
		if float64(wet[i]) < seaShare*float64(fx*fy) {
			continue
		}
		mean := slow[i] / float64(wet[i])
		depth := math.Min(math.Max(1/(mean*mean), 1), 65535)
		binary.LittleEndian.PutUint16(cells[i*2:], uint16(depth+0.5))
		sea++
		deepest = math.Max(deepest, depth)
	}

	size, err := write(outPath, "GDP1", outW, outH, cells)
	if err != nil {
		return err
	}
	fmt.Printf("%s: %dx%d cells, %d sea (%.1f%%), deepest %.0f m, %d bytes\n",
		outPath, outW, outH, sea, 100*float64(sea)/float64(outW*outH), deepest, size)

	countries, err := geo.LoadFeatures(res.Countries)
	if err != nil {
		return fmt.Errorf("countries: %w", err)
	}
	for i := range countries {
		countries[i].Index()
	}
	inCountry := func(i int) bool {
		lon := -180 + (float64(i%elevW)+0.5)*360/elevW
		lat := 90 - (float64(i/elevW)+0.5)*180/elevH
		for c := range countries {
			if countries[c].Contains(lon, lat) {
				return true
			}
		}
		return false
	}

	codes := make([]byte, elevW*elevH)
	land, low, highest := 0, 0, 0.0
	for i := range dry {
		h := 0.0
		switch {
		case float64(dry[i]) >= (1-seaShare)*float64(ex*ey):
			h = high[i] / float64(dry[i])
		case whole[i]/float64(ex*ey) >= lowLand && inCountry(i):
			low++ // land below the sea's level
		default:
			continue
		}
		codes[i] = relief.Code(h)
		land++
		highest = math.Max(highest, h)
	}
	size, err = write(elevPath, "GEL1", elevW, elevH, codes)
	if err != nil {
		return err
	}
	fmt.Printf("%s: %dx%d cells, %d land (%.1f%%; %d of them at or below sea level), highest cell %.0f m, %d bytes\n",
		elevPath, elevW, elevH, land, 100*float64(land)/float64(elevW*elevH), low, highest, size)
	return nil
}

/**
 * write - Stores one grid: its magic, its size, then its cells gzipped
 * @param path - The file to write
 * @param magic - The four bytes the file starts with
 * @param w - Cells per row
 * @param h - Rows
 * @param cells - The grid, row by row
 * @returns int - The size of the file, in bytes
 * @returns error - When the cells cannot be packed or the file written
 */
func write(path, magic string, w, h int, cells []byte) (int, error) {
	var out bytes.Buffer
	out.WriteString(magic)
	binary.Write(&out, binary.LittleEndian, uint16(w))
	binary.Write(&out, binary.LittleEndian, uint16(h))
	zw, err := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if err != nil {
		return 0, err
	}
	if _, err := zw.Write(cells); err != nil {
		return 0, err
	}
	if err := zw.Close(); err != nil {
		return 0, err
	}
	return out.Len(), os.WriteFile(path, out.Bytes(), 0o644)
}
