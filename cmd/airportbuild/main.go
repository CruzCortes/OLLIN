// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Airport Build Tool
//
// Preprocesses the OurAirports list (ourairports.com: every airfield in
// the world, about 86,000 of them, released into the public domain) into
// the compact list of airports that /world=airports draws.
//
// Kept: airports with scheduled airline flights and a three-letter IATA
// code, classed by the source as large, medium or small. Left out:
// everything else (airstrips, heliports, seaplane bases, closed fields,
// and airports no airline flies to). That is a few thousand of the
// 86,000: the ones people actually travel through.
//
// The source is a file somebody else wrote, so it is read as data and
// nothing more: every field is checked (codes are letters, coordinates
// are on the Earth), and text is stripped of control characters and cut
// to length before it goes in the binary.
//
// Run from the repo root:  go run ./cmd/airportbuild   (or: make airports)
// Nothing here touches the network; `make airports-fetch` does the
// download. The file format is internal/world/aviation's (codec.go).

package main

import (
	"bufio"
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/CruzCortes/OLLIN/internal/world/aviation"
)

// defaultSrc and defaultOut are the paths used when the flags are not given.
const (
	defaultSrc = "res/data/source/airports/airports.csv"
	defaultOut = "res/data/aviation/airports.bin"

	// maxText is the longest city or name kept, in characters.
	maxText = 60

	// feetToMetres turns the source's elevations, in feet, into metres.
	feetToMetres = 0.3048
)

// wanted are the columns the tool reads, by the names in the file's first
// line.
var wanted = []string{
	"type", "name", "latitude_deg", "longitude_deg", "elevation_ft",
	"iso_country", "municipality", "scheduled_service", "icao_code", "iata_code",
}

// sizeOf maps the source's classes to OLLIN's sizes.
var sizeOf = map[string]aviation.Size{
	"large_airport":  aviation.Hub,
	"medium_airport": aviation.Regional,
	"small_airport":  aviation.Local,
}

/**
 * main - Reads the flags and builds the airport list
 */
func main() {
	src := flag.String("src", defaultSrc, "the OurAirports airports.csv to read")
	out := flag.String("out", defaultOut, "the airport list to write")
	flag.Parse()
	if err := run(*src, *out); err != nil {
		fmt.Fprintln(os.Stderr, "airportbuild:", err)
		os.Exit(1)
	}
}

/**
 * run - Builds the airport list from the OurAirports file
 * @param src - The OurAirports airports.csv to read
 * @param out - The airport list to write
 * @returns error - When the source cannot be read, holds no airport worth
 *                  keeping, or the list cannot be written
 */
func run(src, out string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("%w (run `make airports-fetch` first)", err)
	}
	defer in.Close()

	list, read, err := parse(bufio.NewReader(in))
	if err != nil {
		return err
	}
	set := aviation.FromAirports(list)
	if set.Len() == 0 {
		return fmt.Errorf("%s: no airports with airline flights found", src)
	}

	// Written beside the old list and moved over it only once whole, so a
	// failed run never leaves half a file where the good one was.
	part := out + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	err = aviation.Encode(f, set)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(part, out)
	}
	if err != nil {
		os.Remove(part)
		return err
	}
	info, err := os.Stat(out)
	if err != nil {
		return err
	}
	fmt.Printf("read %d airfields, kept %d airports: %d hubs, %d regional, %d local\n",
		read, set.Len(), set.Count(aviation.Hub), set.Count(aviation.Regional), set.Count(aviation.Local))
	fmt.Printf("wrote %s (%d bytes)\n", out, info.Size())
	return nil
}

/**
 * parse - Reads the CSV and keeps the airports worth keeping
 * @param r - The file's contents
 * @returns list - The airports kept
 * @returns read - How many rows were looked at
 * @returns err - When the first line lacks a wanted column, or the CSV
 *                cannot be read
 */
func parse(r io.Reader) (list []aviation.Airport, read int, err error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	head, err := cr.Read()
	if err != nil {
		return nil, 0, fmt.Errorf("reading the first line: %w", err)
	}
	col := map[string]int{}
	for i, name := range head {
		col[strings.TrimSpace(name)] = i
	}
	for _, name := range wanted {
		if _, ok := col[name]; !ok {
			return nil, 0, fmt.Errorf("the file has no %q column: not an OurAirports list", name)
		}
	}

	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, read, err
		}
		read++
		field := func(name string) string {
			if i := col[name]; i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		if a, ok := airport(field); ok {
			list = append(list, a)
		}
	}
	return list, read, nil
}

/**
 * airport - Turns one row into an airport
 * @param field - Gives the row's value for a column name
 * @returns aviation.Airport - The airport, with every field checked
 * @returns bool - False for a row that is not one to keep
 */
func airport(field func(string) string) (aviation.Airport, bool) {
	size, ok := sizeOf[field("type")]
	if !ok || field("scheduled_service") != "yes" {
		return aviation.Airport{}, false
	}
	iata, icao := strings.ToUpper(field("iata_code")), strings.ToUpper(field("icao_code"))
	if len(iata) != 3 || !letters(iata, false) {
		return aviation.Airport{}, false
	}
	if len(icao) != 4 || !letters(icao, true) {
		icao = ""
	}
	lat, errLat := strconv.ParseFloat(field("latitude_deg"), 64)
	lon, errLon := strconv.ParseFloat(field("longitude_deg"), 64)
	if errLat != nil || errLon != nil || math.IsNaN(lat) || math.IsNaN(lon) ||
		math.Abs(lat) > 90 || math.Abs(lon) > 180 {
		return aviation.Airport{}, false
	}
	country := strings.ToUpper(field("iso_country"))
	if len(country) != 2 || !letters(country, false) {
		country = ""
	}
	metres := 0
	if feet, err := strconv.ParseFloat(field("elevation_ft"), 64); err == nil && math.Abs(feet) < 30000 {
		metres = int(math.Round(feet * feetToMetres))
	}
	return aviation.Airport{
		IATA: iata, ICAO: icao, Size: size,
		Lat: lat, Lon: lon, Metres: metres,
		Country: country,
		City:    clean(field("municipality")),
		Name:    clean(field("name")),
	}, true
}

/**
 * letters - Reports whether a code is all A to Z
 * @param s - The code
 * @param digits - True to allow 0 to 9 as well
 * @returns bool - True when every character is allowed
 */
func letters(s string, digits bool) bool {
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z') && !(digits && r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

/**
 * clean - Makes text from the file safe to show
 * @param s - A name as the file has it
 * @returns string - Printable characters only, single spaces, cut to maxText
 */
func clean(s string) string {
	var b strings.Builder
	n, space := 0, false
	for _, r := range s {
		if unicode.IsSpace(r) {
			space = b.Len() > 0
			continue
		}
		if !unicode.IsPrint(r) || r == unicode.ReplacementChar {
			continue
		}
		if space {
			b.WriteByte(' ')
			n++
			space = false
		}
		if n >= maxText {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}
