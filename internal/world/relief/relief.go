// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Elevation Layer
//
// The height of the land, as a world layer (/world=elevation): every
// piece of dry ground the globe leaves blank is given a mark and a colour
// for how high it stands, so plains, uplands, mountain chains and ice
// caps can be told apart at a glance.
//
//     ,    lowland          under 200 m       slate
//     ;    upland           200 to 700 m      stone
//     ^    hills            700 to 1,500 m    sand
//     ^    mountains        1,500 to 3,000 m  ochre
//     ^ ▲  high mountains   3,000 to 4,500 m  pale
//     ^ ▲  the highest      over 4,500 m      white
//
// High ground is not a wall of triangles: a plateau the size of Tibet
// would be a solid block. Peaks are scattered among carets instead, one
// cell in five on high mountains and one in three on the highest, so
// the ground reads as rough and the height is still carried by colour.
//
// The marks are chosen to be none of the ones the night side's city
// lights use (. : *) or the globe's own (▪ · •): a light on a plain is
// still a light, and rubble is still rubble. The colours run from a slate
// dimmer than the borders up to white, with no green: borders stay the
// strongest lines on low ground, and the eye is drawn to what is high.
//
// The heights come from res/data/relief/elevation.bin (cmd/depthbuild, from
// NOAA's ETOPO 2022): a quarter of a degree per cell, the average height
// of the land in it. So a mark is the height of its surroundings, not of
// a summit: Everest's cell stands near 5,400 m, not 8,849, and no cell
// in the file is above 6,200. The grid is kept as a pyramid, each level
// half as fine as the one before, and a view reads the coarsest level
// whose cells are no bigger than the ground one screen cell covers, so
// that from far out a cell shows the average of what is under it rather
// than one arbitrary point.
//
// The sea is left alone (it is not land with a height of zero), and so
// are the globe's borders and rim. Over land the layer takes the place of
// the globe's grid dots: a mark for the ground says more than a dot of
// the grid, and the grid still shows across the sea.

package relief

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"math"

	world "github.com/CruzCortes/OLLIN/internal/world/core"
)

// ID is the layer's canonical name.
const ID = "elevation"

// top is the height the highest code in the file stands for, metres.
const top = 8850.0

// The tones this layer paints, as offsets from wherever its palette sits
// in the painter's. Tone 0 is "nothing here".
const (
	ToneLow uint8 = iota + 1
	ToneUpland
	ToneHills
	ToneMountains
	ToneHigh
	ToneHighest
)

// band is one step of the ladder: land below Under is drawn with Glyph in
// the colour of Tone.
type band struct {
	Under float64 // metres
	Glyph rune
	Tone  uint8
	Name  string
	Peaks int // a peak (▲) every 2*Peaks-1 cells along a row; 0 = none
}

// bands is the ladder, lowest first; the last has no upper limit.
var bands = []band{
	{200, ',', ToneLow, "lowland", 0},
	{700, ';', ToneUpland, "upland", 0},
	{1500, '^', ToneHills, "hills", 0},
	{3000, '^', ToneMountains, "mountains", 0},
	{4500, '^', ToneHigh, "high mountains", 3},
	{math.Inf(1), '^', ToneHighest, "the highest ground", 2},
}

// peak is the mark scattered over high ground.
const peak = '▲'

// Palette is the colours behind the layer's tones, as hex strings: index
// 0 is tone 1 (ToneLow).
func Palette() []string {
	return []string{
		"#3B4A57", // lowland: slate, dimmer than the globe's borders
		"#6A6C63", // upland: stone
		"#9A8763", // hills: sand
		"#C29A5F", // mountains: ochre
		"#E2C79C", // high mountains: pale
		"#FFFFFF", // the highest: white
	}
}

// IsMark reports whether a glyph is one this layer draws. The painter
// uses it to tell ground this layer filled from what the globe drew.
func IsMark(r rune) bool { return r == ',' || r == ';' || r == '^' || r == peak }

// level is the grid at one resolution: a code per cell, 0 = sea.
type level struct {
	w, h  int
	codes []uint8
}

// Map is the height of the land.
type Map struct {
	levels  []level // finest first
	baseDeg float64 // degrees per cell of the finest
}

/**
 * Load - Decodes the embedded grid and builds the pyramid
 *
 * The file is "GEL1", the grid's width and height as two little-endian
 * uint16, then its codes gzipped, one byte a cell.
 *
 * @param data - Contents of res/data/relief/elevation.bin
 * @returns *Map - The map; nil when there is an error
 * @returns error - When the file is not an elevation grid, cannot be
 *                  unpacked, or does not hold width*height cells
 */
func Load(data []byte) (*Map, error) {
	if len(data) < 8 || string(data[:4]) != "GEL1" {
		return nil, errors.New("relief: not an elevation grid")
	}
	w := int(binary.LittleEndian.Uint16(data[4:]))
	h := int(binary.LittleEndian.Uint16(data[6:]))
	zr, err := gzip.NewReader(bytes.NewReader(data[8:]))
	if err != nil {
		return nil, err
	}
	codes, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	if w == 0 || h == 0 || len(codes) != w*h {
		return nil, errors.New("relief: grid size does not match its header")
	}
	return FromCodes(w, h, codes), nil
}

/**
 * FromCodes - Builds a map, with its coarser levels, from a grid of codes
 *
 * The grid is halved for as long as its width and height are both even
 * and its cells are under 4 degrees: the shipped quarter-degree grid
 * gives five levels, the coarsest of 4 degrees a cell.
 *
 * @param w, h - Cells across and down; codes must hold w*h of them
 * @param codes - A code per cell (see Code; 0 = sea), west to east from
 *                180°W, north to south from 90°N. Kept, not copied.
 * @returns *Map - The map
 */
func FromCodes(w, h int, codes []uint8) *Map {
	m := &Map{baseDeg: 360 / float64(w)}
	m.levels = append(m.levels, level{w, h, codes})
	for {
		prev := m.levels[len(m.levels)-1]
		if prev.w%2 != 0 || prev.h%2 != 0 || 360/float64(prev.w) >= 4 {
			break
		}
		m.levels = append(m.levels, halve(prev))
	}
	return m
}

// halve makes the next coarser level. Four cells become one: land when at
// least two of them are (so coasts neither grow nor shrink as you pull
// back), at the average height of those that are.
func halve(p level) level {
	n := level{p.w / 2, p.h / 2, make([]uint8, (p.w/2)*(p.h/2))}
	for y := 0; y < n.h; y++ {
		for x := 0; x < n.w; x++ {
			land, sum := 0, 0.0
			for _, c := range [4]uint8{
				p.codes[2*y*p.w+2*x], p.codes[2*y*p.w+2*x+1],
				p.codes[(2*y+1)*p.w+2*x], p.codes[(2*y+1)*p.w+2*x+1],
			} {
				if c != 0 {
					land++
					sum += Metres(c)
				}
			}
			if land >= 2 {
				n.codes[y*n.w+x] = Code(sum / float64(land))
			}
		}
	}
	return n
}

// Code is the byte a height is stored as, 1 + round(254*sqrt(m/top)): never
// 0, which is the sea. A step is 10 m wide at 200 m and 70 m at the top.
func Code(metres float64) uint8 {
	return uint8(1 + math.Round(254*math.Sqrt(math.Min(math.Max(metres, 0), top)/top)))
}

// Metres is the height a code stands for. Not for code 0, the sea, which
// would come back higher than top.
func Metres(code uint8) float64 {
	f := float64(code-1) / 254
	return f * f * top
}

/**
 * At - The height of the land at a place
 *
 * The level read is the coarsest whose cells are no bigger than
 * degPerCell. A longitude outside -180..180 wraps round, and a latitude
 * past a pole reads the row at the pole.
 *
 * @param lat, lon - The place, degrees
 * @param degPerCell - Degrees of ground one screen cell spans: picks how
 *                     fine a level is read
 * @returns metres - Height above the sea; 0 when it is sea
 * @returns land - False for the sea
 */
func (m *Map) At(lat, lon, degPerCell float64) (metres float64, land bool) {
	lv := m.levels[0]
	for i := 1; i < len(m.levels) && m.baseDeg*float64(int(1)<<i) <= degPerCell; i++ {
		lv = m.levels[i]
	}
	x := int(math.Floor((lon + 180) / 360 * float64(lv.w)))
	y := int(math.Floor((90 - lat) / 180 * float64(lv.h)))
	x = ((x % lv.w) + lv.w) % lv.w
	if y < 0 {
		y = 0
	} else if y >= lv.h {
		y = lv.h - 1
	}
	c := lv.codes[y*lv.w+x]
	if c == 0 {
		return 0, false
	}
	return Metres(c), true
}

// Describe names the kind of ground a height is ("mountains").
func Describe(metres float64) string { return bandOf(metres).Name }

// bandOf is the step of the ladder a height falls on.
func bandOf(metres float64) band {
	for _, b := range bands {
		if metres < b.Under {
			return b
		}
	}
	return bands[len(bands)-1]
}

// Layer describes the layer for /world.
func (m *Map) Layer() world.Layer {
	return world.Layer{
		ID:          ID,
		Aliases:     []string{"elev", "relief", "terrain", "topo", "height"},
		Title:       "Elevation",
		Description: "The height of the land: , lowland  ; upland  ^ hills and mountains  ▲ high mountains, dim slate up to white.",
	}
}

// Locate maps a screen cell to the place on Earth it shows. ok is false
// off the globe; edge is true on the globe's rim.
type Locate func(x, y int) (lat, lon float64, edge, ok bool)

/**
 * Lay - Draws the land's height into one view of the globe
 *
 * Blank cells and the globe's grid dots are drawn over where they show
 * land; borders and the rim are the globe's, and stay.
 *
 * @param grid - The globe's rune grid; the layer's marks are written into
 *               its cells that show land
 * @param at - Maps a screen cell to the place it shows
 * @param degPerCell - Degrees of ground one screen cell spans
 * @returns [][]uint8 - Tone per cell, same shape as the grid; 0 = the
 *                      layer drew nothing there
 */
func (m *Map) Lay(grid [][]rune, at Locate, degPerCell float64) [][]uint8 {
	tones := make([][]uint8, len(grid))
	for y, row := range grid {
		tones[y] = make([]uint8, len(row))
		for x, glyph := range row {
			if glyph != ' ' && glyph != '·' {
				continue
			}
			lat, lon, edge, ok := at(x, y)
			if !ok || edge {
				continue
			}
			h, land := m.At(lat, lon, degPerCell)
			if !land {
				continue
			}
			b := bandOf(h)
			row[x], tones[y][x] = b.Glyph, b.Tone
			// Peaks fall on a slanted lattice, each row shifted from the one
			// above, so no two are side by side or one over the other.
			if b.Peaks > 0 && (x+2*y)%(2*b.Peaks-1) == 0 {
				row[x] = peak
			}
		}
	}
	return tones
}
