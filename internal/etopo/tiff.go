// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// ETOPO Reader
//
// Reads NOAA's ETOPO 2022 relief model for the build tools that shrink
// it (cmd/depthbuild, cmd/terrainbuild), and the USGS elevation files
// cmd/terrainbuild cuts its fine regions from. It is a small TIFF reader
// written for exactly those files' layout (tiled, deflate or LZW, 32-bit
// float with the floating-point predictor); it refuses anything else
// rather than guess. Nothing in the running app uses it.

package etopo

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

// TIFF is an open file of the one layout this reader takes.
type TIFF struct {
	r            io.ReaderAt
	W, H         int // pixels across and down
	TileW, TileH int // pixels in one tile
	// Where the file sits on the Earth, for the files that say: the
	// top-left corner of the top-left pixel, and pixels per degree.
	North, West float64
	PerDegree   float64

	packing int // how the tiles are packed: deflate or lzw
	offsets []uint32
	counts  []uint32
}

// The TIFF tags the reader looks at, and the values a file must have for
// some of them.
const (
	tagWidth, tagHeight         = 256, 257
	tagBits, tagCompression     = 258, 259
	tagSamples, tagPredictor    = 277, 317
	tagTileW, tagTileH          = 322, 323
	tagTileOffsets, tagTileSize = 324, 325
	tagSampleFormat             = 339

	tagPixelScale, tagTiepoint = 33550, 33922

	lzw, deflate, floatPredictor, ieeeFloat = 5, 8, 3, 3
)

/**
 * Open - Reads a TIFF's header and tile table
 *
 * Refuses any layout other than the one this reader is written for.
 *
 * @param r - The file
 * @returns *TIFF - The file, ready for EachTile
 * @returns error - When the file cannot be read or has another layout
 */
func Open(r io.ReaderAt) (*TIFF, error) {
	head := make([]byte, 8)
	if _, err := r.ReadAt(head, 0); err != nil {
		return nil, err
	}
	if string(head[:2]) != "II" || binary.LittleEndian.Uint16(head[2:]) != 42 {
		return nil, fmt.Errorf("not a little-endian classic TIFF")
	}
	ifd := int64(binary.LittleEndian.Uint32(head[4:]))

	n := make([]byte, 2)
	if _, err := r.ReadAt(n, ifd); err != nil {
		return nil, err
	}
	entries := make([]byte, 12*int(binary.LittleEndian.Uint16(n)))
	if _, err := r.ReadAt(entries, ifd+2); err != nil {
		return nil, err
	}

	t := &TIFF{r: r}
	want := map[int]int{tagBits: 32, tagSamples: 1, tagPredictor: floatPredictor, tagSampleFormat: ieeeFloat}
	for i := 0; i+12 <= len(entries); i += 12 {
		e := entries[i : i+12]
		tag := int(binary.LittleEndian.Uint16(e))
		typ := binary.LittleEndian.Uint16(e[2:])
		count := int(binary.LittleEndian.Uint32(e[4:]))
		value := int(binary.LittleEndian.Uint32(e[8:]))
		if typ == 3 { // SHORT: the value sits in the first two bytes
			value = int(binary.LittleEndian.Uint16(e[8:]))
		}

		if must, ok := want[tag]; ok {
			if value != must {
				return nil, fmt.Errorf("TIFF tag %d is %d, this reader takes only %d", tag, value, must)
			}
			delete(want, tag)
		}
		switch tag {
		case tagCompression:
			if value != deflate && value != lzw {
				return nil, fmt.Errorf("TIFF compression %d: this reader takes only deflate and LZW", value)
			}
			t.packing = value
		case tagPixelScale, tagTiepoint:
			raw := make([]byte, 8*count)
			if _, err := r.ReadAt(raw, int64(binary.LittleEndian.Uint32(e[8:]))); err != nil {
				return nil, err
			}
			at := func(i int) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(raw[i*8:])) }
			switch {
			case typ != 12:
			case tag == tagPixelScale && count >= 1 && at(0) > 0:
				t.PerDegree = 1 / at(0)
			case tag == tagTiepoint && count >= 6:
				// The tiepoint pins pixel (i, j) to a place; all the
				// files read here pin the corner (0, 0).
				t.West, t.North = at(3), at(4)
			}
		case tagWidth:
			t.W = value
		case tagHeight:
			t.H = value
		case tagTileW:
			t.TileW = value
		case tagTileH:
			t.TileH = value
		case tagTileOffsets, tagTileSize:
			if typ != 4 {
				return nil, fmt.Errorf("TIFF tag %d has type %d, this reader takes only 32-bit offsets", tag, typ)
			}
			raw := make([]byte, 4*count)
			if _, err := r.ReadAt(raw, int64(binary.LittleEndian.Uint32(e[8:]))); err != nil {
				return nil, err
			}
			list := make([]uint32, count)
			for j := range list {
				list[j] = binary.LittleEndian.Uint32(raw[j*4:])
			}
			if tag == tagTileOffsets {
				t.offsets = list
			} else {
				t.counts = list
			}
		}
	}
	if t.packing == 0 {
		return nil, fmt.Errorf("TIFF tag %d is missing", tagCompression)
	}
	for tag := range want {
		return nil, fmt.Errorf("TIFF tag %d is missing", tag)
	}
	across, down := (t.W+t.TileW-1)/max(t.TileW, 1), (t.H+t.TileH-1)/max(t.TileH, 1)
	if t.W == 0 || t.H == 0 || t.TileW == 0 || t.TileH == 0 ||
		len(t.offsets) != across*down || len(t.counts) != len(t.offsets) {
		return nil, fmt.Errorf("not a tiled TIFF this reader can take")
	}
	return t, nil
}

/**
 * EachTile - Decodes every tile in turn and hands it to visit
 *
 * The slice of elevations is reused from one tile to the next: visit must
 * not keep it. Every tile is whole, so one on the right or bottom edge
 * runs past W or H; it is for visit to leave those pixels out.
 *
 * @param visit - Called with the tile's top-left pixel (x0, y0) and its
 *                elevations in metres, row by row, TileW x TileH
 * @returns error - The first tile that cannot be read or unpacked
 */
func (t *TIFF) EachTile(visit func(x0, y0 int, elev []float32)) error {
	across := (t.W + t.TileW - 1) / t.TileW
	raw := make([]byte, t.TileW*t.TileH*4)
	elev := make([]float32, t.TileW*t.TileH)

	for i, off := range t.offsets {
		packed := make([]byte, t.counts[i])
		if _, err := t.r.ReadAt(packed, int64(off)); err != nil {
			return fmt.Errorf("tile %d: %w", i, err)
		}
		if t.packing == lzw {
			if err := unLZW(packed, raw); err != nil {
				return fmt.Errorf("tile %d: %w", i, err)
			}
		} else {
			zr, err := zlib.NewReader(bytes.NewReader(packed))
			if err != nil {
				return fmt.Errorf("tile %d: %w", i, err)
			}
			if _, err := io.ReadFull(zr, raw); err != nil {
				return fmt.Errorf("tile %d: %w", i, err)
			}
			zr.Close()
		}

		// Undo the floating-point predictor, a row at a time: the bytes
		// were differenced along the row, and before that regrouped so
		// that all the pixels' most significant bytes come first, then
		// the next most significant, and so on.
		for y := 0; y < t.TileH; y++ {
			row := raw[y*t.TileW*4 : (y+1)*t.TileW*4]
			for j := 1; j < len(row); j++ {
				row[j] += row[j-1]
			}
			for x := 0; x < t.TileW; x++ {
				bits := uint32(row[x])<<24 | uint32(row[t.TileW+x])<<16 |
					uint32(row[2*t.TileW+x])<<8 | uint32(row[3*t.TileW+x])
				elev[y*t.TileW+x] = math.Float32frombits(bits)
			}
		}
		visit((i%across)*t.TileW, (i/across)*t.TileH, elev)
	}
	return nil
}
