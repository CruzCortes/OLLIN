// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Fault Build Tool
//
// Preprocesses two published data sets into the compact fault map that
// /world=faults draws and /destruction=quake breaks along:
//
//   MAJOR  The boundaries between the tectonic plates, from Peter Bird's
//          model PB2002 ("An updated digital model of plate boundaries",
//          Geochemistry Geophysics Geosystems 4(3), 2003,
//          doi:10.1029/2001GC000252): 5,819 short steps, each classed as
//          subduction, spreading ridge, transform, rift or collision.
//          Steps are joined into one line for as long as the two plates
//          stay the same, and the line takes the class most of it has (a
//          mid-ocean ridge is spreading ridge and transform fault by
//          turns; an earthquake breaks along it all the same).
//
//   OTHER  The active faults inside the plates, from the GEM Global
//          Active Faults Database (Styron & Pagani, Earthquake Spectra
//          36, 2020, doi:10.1177/8755293020944182), licensed Creative
//          Commons Attribution-ShareAlike 4.0: about 9,600 faults,
//          half of them named. The plate boundaries GEM itself copied
//          from Bird are left out, since MAJOR has them.
//
// The output, res/data/faults/faults.bin, is derived from both; the GEM
// part of it stays under CC BY-SA 4.0 and both sources must be credited
// wherever the app's data is credited (see DATA_LICENSES.md).
//
// Run from the repo root:  go run ./cmd/faultbuild   (or: make faults)
// Nothing here touches the network; `make faults-fetch` does the download.
//
// File format (little-endian):
//   "GFL1"            4-byte magic
//   gzip of:
//     uint32 count
//     per fault:
//       uint8  kind          a faults.Kind (internal/world/faults)
//       uint8  name length, then the name (UTF-8)
//       uint16 points
//       per point: int16 latitude, int16 longitude, in 0.01 degrees

package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/world/faults"
)

const (
	// platesPath and faultsPath are the two sources read; outPath is the
	// fault map written.
	platesPath = "res/data/source/faults/PB2002_steps.dat.txt"
	faultsPath = "res/data/source/faults/gem_active_faults_harmonized.geojson"
	outPath    = "res/data/faults/faults.bin"

	// slack is how far a point may be from the simplified line through
	// its neighbours and be dropped, in degrees (about 2 km).
	slack = 0.02
)

// fault is one line of the map: a plate boundary or an active fault.
type fault struct {
	kind   faults.Kind
	name   string
	points [][2]float64 // lat, lon
}

/**
 * main - Builds the fault map and reports what it holds
 */
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "faultbuild:", err)
		os.Exit(1)
	}
}

/**
 * run - Reads both sources and writes the fault map
 *
 * The plate boundaries are written first, then the other faults. A name
 * longer than 255 bytes is cut to fit its length byte.
 *
 * @returns error - When a source cannot be read or the map written
 */
func run() error {
	major, err := plateBoundaries()
	if err != nil {
		return fmt.Errorf("%s (run `make faults-fetch` first): %w", platesPath, err)
	}
	other, err := activeFaults()
	if err != nil {
		return fmt.Errorf("%s (run `make faults-fetch` first): %w", faultsPath, err)
	}
	all := append(major, other...)

	var raw bytes.Buffer
	binary.Write(&raw, binary.LittleEndian, uint32(len(all)))
	points := 0
	for _, f := range all {
		name := f.name
		for len(name) > 255 {
			name = name[:len(name)-1]
		}
		raw.WriteByte(byte(f.kind))
		raw.WriteByte(uint8(len(name)))
		raw.WriteString(name)
		binary.Write(&raw, binary.LittleEndian, uint16(len(f.points)))
		for _, p := range f.points {
			binary.Write(&raw, binary.LittleEndian, int16(math.Round(p[0]*100)))
			binary.Write(&raw, binary.LittleEndian, int16(math.Round(p[1]*100)))
		}
		points += len(f.points)
	}

	var out bytes.Buffer
	out.WriteString("GFL1")
	zw, _ := gzip.NewWriterLevel(&out, gzip.BestCompression)
	if _, err := zw.Write(raw.Bytes()); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := os.WriteFile(outPath, out.Bytes(), 0o644); err != nil {
		return err
	}
	fmt.Printf("%s: %d plate-boundary lines, %d other faults, %d points, %d bytes\n",
		outPath, len(major), len(other), points, out.Len())
	return nil
}

// plates are the names behind PB2002's two-letter codes (Bird 2003, table 1).
var plates = map[string]string{
	"AF": "Africa", "AM": "Amur", "AN": "Antarctica", "AP": "Altiplano", "AR": "Arabia",
	"AS": "Aegean Sea", "AT": "Anatolia", "AU": "Australia", "BH": "Birds Head",
	"BR": "Balmoral Reef", "BS": "Banda Sea", "BU": "Burma", "CA": "Caribbean",
	"CL": "Caroline", "CO": "Cocos", "CR": "Conway Reef", "EA": "Easter", "EU": "Eurasia",
	"FT": "Futuna", "GP": "Galapagos", "IN": "India", "JF": "Juan de Fuca",
	"JZ": "Juan Fernandez", "KE": "Kermadec", "MA": "Mariana", "MN": "Manus", "MO": "Maoke",
	"MS": "Molucca Sea", "NA": "North America", "NB": "North Bismarck", "ND": "North Andes",
	"NH": "New Hebrides", "NI": "Niuafo'ou", "NZ": "Nazca", "OK": "Okhotsk", "ON": "Okinawa",
	"PA": "Pacific", "PM": "Panama", "PS": "Philippine Sea", "RI": "Rivera", "SA": "South America",
	"SB": "South Bismarck", "SC": "Scotia", "SL": "Shetland", "SO": "Somalia",
	"SS": "Solomon Sea", "SU": "Sunda", "SW": "Sandwich", "TI": "Timor", "TO": "Tonga",
	"WL": "Woodlark", "YA": "Yangtze",
}

// plateKinds sorts PB2002's seven classes of step into the map's kinds.
var plateKinds = map[string]faults.Kind{
	"SUB": faults.Subduction, "OSR": faults.Ridge, "OTF": faults.Transform, "CTF": faults.Transform,
	"CRB": faults.Rift, "CCB": faults.Collision, "OCB": faults.Collision,
}

/**
 * plateBoundaries - Reads PB2002's steps and joins them into lines
 *
 * Steps are joined for as long as the two plates stay the same and each
 * step starts where the last ended. A line takes the class most of its
 * steps have; on a tie, the one that comes first in faults.Kind.
 *
 * @returns []fault - One line per stretch of boundary, named for its plates
 * @returns error - When the file cannot be read, or a line of it has too
 *                  few fields, an unknown class or unknown plates
 */
func plateBoundaries() ([]fault, error) {
	file, err := os.Open(platesPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var out []fault
	var votes []map[faults.Kind]int // per line: how many steps of each class
	var pair string
	lines := bufio.NewScanner(file)
	for n := 1; lines.Scan(); n++ {
		// seq, plates, lon, lat, lon, lat, ... class. A colon before a
		// field and a star after the class are the paper's own marks.
		f := strings.Fields(strings.NewReplacer(":", " ", "*", " ").Replace(lines.Text()))
		if len(f) == 0 {
			continue
		}
		if len(f) < 8 {
			return nil, fmt.Errorf("line %d: %d fields", n, len(f))
		}
		kind, ok := plateKinds[f[len(f)-1]]
		if !ok {
			return nil, fmt.Errorf("line %d: unknown class %q", n, f[len(f)-1])
		}
		var c [4]float64
		for i := range c {
			if c[i], err = strconv.ParseFloat(f[2+i], 64); err != nil {
				return nil, fmt.Errorf("line %d: %w", n, err)
			}
		}
		from, to := [2]float64{c[1], wrap(c[0])}, [2]float64{c[3], wrap(c[2])}

		a, b, cut := strings.Cut(f[1], "-")
		if !cut {
			// Subduction is written with a slash leaning toward the
			// plate that goes under.
			if a, b, cut = strings.Cut(f[1], "/"); !cut {
				a, b, cut = strings.Cut(f[1], "\\")
			}
		}
		if !cut || plates[a] == "" || plates[b] == "" {
			return nil, fmt.Errorf("line %d: unknown plates %q", n, f[1])
		}

		if last := len(out) - 1; last >= 0 && pair == f[1] &&
			out[last].points[len(out[last].points)-1] == from {
			out[last].points = append(out[last].points, to)
			votes[last][kind]++
			continue
		}
		pair = f[1]
		out = append(out, fault{name: plates[a] + " / " + plates[b], points: [][2]float64{from, to}})
		votes = append(votes, map[faults.Kind]int{kind: 1})
	}
	for i := range out {
		most := 0
		for kind, n := range votes[i] {
			if n > most || (n == most && kind < out[i].kind) {
				out[i].kind, most = kind, n
			}
		}
	}
	return out, lines.Err()
}

/**
 * wrap - Brings a longitude into -180 to 180
 * @param lon - Degrees, as the source has them (PB2002 runs past 180)
 * @returns float64 - The same meridian, written within -180 to 180
 */
func wrap(lon float64) float64 {
	for lon > 180 {
		lon -= 360
	}
	for lon < -180 {
		lon += 360
	}
	return lon
}

/**
 * activeFaults - Reads GEM's faults, leaving out the plate boundaries
 *
 * Only LineString features are taken. A fault left with fewer than two
 * points, or more than the 65535 the file can count, is dropped.
 *
 * @returns []fault - Each fault simplified, with its name and kind
 * @returns error - When the file cannot be read or is not the GeoJSON
 *                  expected
 */
func activeFaults() ([]fault, error) {
	data, err := os.ReadFile(faultsPath)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Features []struct {
			Properties struct {
				Name    string `json:"name"`
				Catalog string `json:"catalog_name"`
				Slip    string `json:"slip_type"`
			} `json:"properties"`
			Geometry struct {
				Type        string      `json:"type"`
				Coordinates [][]float64 `json:"coordinates"`
			} `json:"geometry"`
		} `json:"features"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}

	var out []fault
	for _, f := range doc.Features {
		p := f.Properties
		if strings.HasPrefix(p.Catalog, "Bird") || f.Geometry.Type != "LineString" {
			continue
		}
		var points [][2]float64
		for _, c := range f.Geometry.Coordinates {
			if len(c) >= 2 && math.Abs(c[1]) <= 90 {
				points = append(points, [2]float64{c[1], wrap(c[0])})
			}
		}
		points = simplify(points)
		if len(points) < 2 || len(points) > 65535 {
			continue
		}
		out = append(out, fault{kind: slipKind(p.Slip), name: strings.TrimSpace(p.Name), points: points})
	}
	return out, nil
}

/**
 * slipKind - Sorts GEM's two dozen slip types into the few the map tells apart
 * @param slip - The fault's slip_type, as GEM writes it
 * @returns faults.Kind - The kind; faults.Other for a type not known
 */
func slipKind(slip string) faults.Kind {
	s := strings.ToLower(slip)
	switch {
	case strings.HasPrefix(s, "subduction"):
		return faults.Subduction
	case strings.HasPrefix(s, "spreading"):
		return faults.Ridge
	case strings.HasSuffix(s, "transform"):
		return faults.Transform
	case strings.HasPrefix(s, "normal"):
		return faults.Normal
	case strings.HasPrefix(s, "reverse"), strings.Contains(s, "thrust"), s == "anticline", s == "syncline":
		return faults.Reverse
	case strings.HasPrefix(s, "dextral"), strings.HasPrefix(s, "sinistral"), strings.HasPrefix(s, "strike"):
		return faults.StrikeSlip
	}
	return faults.Other
}

/**
 * simplify - Drops the points a line does not need (Douglas-Peucker)
 * @param p - The line, as lat, lon pairs
 * @returns [][2]float64 - The line with no point further than slack from it
 */
func simplify(p [][2]float64) [][2]float64 {
	if len(p) < 3 {
		return p
	}
	a, b := p[0], p[len(p)-1]
	far, at := 0.0, 0
	for i := 1; i < len(p)-1; i++ {
		if d := offLine(p[i], a, b); d > far {
			far, at = d, i
		}
	}
	if far <= slack {
		return [][2]float64{a, b}
	}
	left := simplify(p[:at+1])
	return append(left[:len(left)-1:len(left)-1], simplify(p[at:])...)
}

/**
 * offLine - How far a point is from the line a-b
 * @param p - The point (lat, lon)
 * @param a - One end of the line
 * @param b - The other end
 * @returns float64 - Degrees, with longitude shrunk as it is on the ground
 *                    at that latitude
 */
func offLine(p, a, b [2]float64) float64 {
	k := math.Cos(p[0] * math.Pi / 180)
	px, py := (p[1]-a[1])*k, p[0]-a[0]
	bx, by := (b[1]-a[1])*k, b[0]-a[0]
	if l := bx*bx + by*by; l > 0 {
		t := math.Min(math.Max((px*bx+py*by)/l, 0), 1)
		px, py = px-t*bx, py-t*by
	}
	return math.Hypot(px, py)
}
