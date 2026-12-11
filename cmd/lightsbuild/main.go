// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Lights Build Tool
//
// Preprocesses NASA's Black Marble night-lights image into the compact
// brightness grids the day/night layer embeds. The source is a
// public-domain equirectangular grayscale JPEG (13500x6750, ~3 km per
// pixel). Two grids are written, one byte per cell, gzip-compressed:
//
//   res/data/sky/lights.bin
//       0.25 degrees per cell (1440x720). What you see from far away:
//       whole regions.
//   res/data/sky/lights_detail.bin
//       0.0625 degrees per cell (5760x2880, about 7 km). What you see
//       zoomed in: the shape of a metropolitan area, its suburbs, the
//       roads between towns.
//
// The detail grid is exactly four times the other in each direction, so
// the two stack into one pyramid (see internal/world/sky/lights.go).
//
// Each output cell blends the BRIGHTEST and the AVERAGE source pixel it
// covers. Pure averaging erases small towns (two lit pixels in ninety);
// pure maximum paints every town as bright as a capital. The blend keeps
// towns visible and cities brighter. Pixels at or below the noise floor
// (JPEG ringing, moonlit snow and desert) count as dark.
//
// To refresh the data: replace the source image and re-run. Nothing here
// touches the network; `make lights-fetch` does the download.
//
// Run from the repo root:  go run ./cmd/lightsbuild   (or: make lights)
//
// File format, both files (little-endian):
//   "GLT1"            4-byte magic
//   uint16 width      cells per row    (west -> east, starting at 180°W)
//   uint16 height     rows             (north -> south, starting at 90°N)
//   gzip(width*height bytes)           0 = dark, 255 = brightest

package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"fmt"
	"image"
	_ "image/jpeg" // the source's format
	_ "image/png"  // a PNG source is read as well
	"os"
)

const (
	// srcPath is the night-lights image read.
	srcPath = "res/data/source/blackmarble/BlackMarble_2016_3km_gray.jpg"

	noiseFloor = 24   // source values at or below this are treated as dark
	maxWeight  = 0.70 // share of the brightest pixel in a cell's value
)

/**
 * main - Builds both grids and reports what they hold
 */
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "lightsbuild:", err)
		os.Exit(1)
	}
}

/**
 * run - Decodes the source image and writes a grid at each size
 *
 * @returns error - When the image cannot be read or a grid cannot be
 *                  written
 */
func run() error {
	f, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open source (run `make lights-fetch` first): %w", err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return fmt.Errorf("decode %s: %w", srcPath, err)
	}

	for _, g := range []struct {
		path string
		w, h int
	}{
		{"res/data/sky/lights.bin", 1440, 720},         // 0.25 degrees per cell
		{"res/data/sky/lights_detail.bin", 5760, 2880}, // 0.0625 degrees per cell
	} {
		if err := write(g.path, downsample(img, g.w, g.h), g.w, g.h); err != nil {
			return err
		}
	}
	return nil
}

/**
 * write - Stores one grid in the GLT1 format and reports what it holds
 * @param outPath - The file to write
 * @param cells - The grid, row by row: 0 = dark, 255 = brightest
 * @param outW - Cells per row
 * @param outH - Rows
 * @returns error - When the cells cannot be packed or the file written
 */
func write(outPath string, cells []byte, outW, outH int) error {
	var zipped bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&zipped, gzip.BestCompression)
	if _, err := zw.Write(cells); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}

	var out bytes.Buffer
	out.WriteString("GLT1")
	binary.Write(&out, binary.LittleEndian, uint16(outW))
	binary.Write(&out, binary.LittleEndian, uint16(outH))
	out.Write(zipped.Bytes())

	if err := os.WriteFile(outPath, out.Bytes(), 0o644); err != nil {
		return err
	}

	lit := 0
	for _, c := range cells {
		if c > 0 {
			lit++
		}
	}
	fmt.Printf("%s: %dx%d cells, %d lit (%.1f%%), %d bytes\n",
		outPath, outW, outH, lit, 100*float64(lit)/float64(len(cells)), out.Len())
	return nil
}

/**
 * downsample - Reduces the source image to a brightness grid
 *
 * Each cell blends the brightest and the average source pixel it covers
 * (see maxWeight), with pixels at or below noiseFloor counted as dark.
 *
 * @param img - The source image
 * @param outW - Cells per row
 * @param outH - Rows
 * @returns []byte - The grid, row by row
 */
func downsample(img image.Image, outW, outH int) []byte {
	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()

	maxV := make([]uint8, outW*outH)
	sum := make([]uint32, outW*outH)
	count := make([]uint32, outW*outH)

	gray, isGray := img.(*image.Gray)

	for y := 0; y < srcH; y++ {
		cy := y * outH / srcH
		for x := 0; x < srcW; x++ {
			var v uint8
			if isGray {
				v = gray.Pix[y*gray.Stride+x]
			} else {
				r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				v = uint8((r*299 + g*587 + bl*114) / 1000 >> 8)
			}
			if v <= noiseFloor {
				v = 0
			} else {
				// Re-stretch what is left above the floor to the full range.
				v = uint8((int(v) - noiseFloor) * 255 / (255 - noiseFloor))
			}

			i := cy*outW + x*outW/srcW
			if v > maxV[i] {
				maxV[i] = v
			}
			sum[i] += uint32(v)
			count[i]++
		}
	}

	cells := make([]byte, outW*outH)
	for i := range cells {
		if count[i] == 0 {
			continue
		}
		mean := float64(sum[i]) / float64(count[i])
		cells[i] = uint8(maxWeight*float64(maxV[i]) + (1-maxWeight)*mean + 0.5)
	}
	return cells
}
