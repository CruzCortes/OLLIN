// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Airports: tests
//
// The airport set (what is kept, the order, lookup by code, the nearest
// airport), the airport file format both ways, and the list embedded in
// OLLIN.

package aviation

import (
	"bytes"
	"math"
	"testing"

	"github.com/CruzCortes/OLLIN/res"
)

// sample is seven airports, four of which a Set keeps: the last three
// have a code already taken, a code too long and a size that does not
// exist.
func sample() []Airport {
	return []Airport{
		{IATA: "ALB", ICAO: "KALB", Size: Regional, Lat: 42.75, Lon: -73.80, Metres: 87, Country: "US", City: "Albany", Name: "Albany International Airport"},
		{IATA: "jfk", ICAO: "kjfk", Size: Hub, Lat: 40.6398, Lon: -73.7789, Metres: 4, Country: "US", City: "New York", Name: "John F Kennedy International Airport"},
		{IATA: "LHR", ICAO: "EGLL", Size: Hub, Lat: 51.4706, Lon: -0.4619, Metres: 25, Country: "GB", City: "London", Name: "London Heathrow Airport"},
		{IATA: "FRG", Size: Local, Lat: 40.73, Lon: -73.41, Country: "US", City: "Farmingdale", Name: "Republic Airport"},
		{IATA: "JFK", Size: Local, Lat: 0, Lon: 0, Name: "an impostor with a code already taken"},
		{IATA: "TOOLONG", Size: Hub, Name: "no three-letter code"},
		{IATA: "BAD", Size: Size(9), Name: "no such size"},
	}
}

// TestSet: hubs come first, an airport is found by IATA or ICAO code in
// any case and with spaces round it, a duplicate code keeps the bigger
// airport, and what has no proper code or size is left out.
func TestSet(t *testing.T) {
	s := FromAirports(sample())
	if s.Len() != 4 {
		t.Fatalf("%d airports kept, want 4", s.Len())
	}
	if got := []int{s.Count(Hub), s.Count(Regional), s.Count(Local)}; got[0] != 2 || got[1] != 1 || got[2] != 1 {
		t.Errorf("counts by size %v, want [2 1 1]", got)
	}
	if all := s.All(); all[0].IATA != "JFK" || all[1].IATA != "LHR" || all[3].IATA != "FRG" {
		t.Errorf("order %s %s %s %s, want hubs first then by code", all[0].IATA, all[1].IATA, all[2].IATA, all[3].IATA)
	}
	for _, code := range []string{"jfk", " JFK ", "kjfk"} {
		a, ok := s.Find(code)
		if !ok || a.City != "New York" {
			t.Errorf("Find(%q) = %v, %v; want New York's hub", code, a, ok)
		}
	}
	if _, ok := s.Find("XXX"); ok {
		t.Error("found an airport nobody has")
	}
}

// TestSetRefusesControlCharacters: an airport whose IATA code is not
// plain letters and digits is left out, such an ICAO code is blanked, and
// city and name lose what cannot be printed.
func TestSetRefusesControlCharacters(t *testing.T) {
	s := FromAirports([]Airport{
		{IATA: "\x1b[J", Size: Hub, Name: "an escape sequence for a code"},
		{IATA: "OKA", ICAO: "\x1bcXX", Size: Hub, City: "Na\x07ha", Name: "\x1bcNaha Airport\n"},
	})
	if s.Len() != 1 {
		t.Fatalf("%d airports kept, want the one with a proper code", s.Len())
	}
	if a := s.All()[0]; a.ICAO != "" || a.City != "Naha" || a.Name != "cNaha Airport" {
		t.Errorf("kept %q %q %q, want control characters gone", a.ICAO, a.City, a.Name)
	}
}

// TestNearest: the closest airport of at least the size asked for, how
// far it is, and none from an empty set.
func TestNearest(t *testing.T) {
	s := FromAirports(sample())
	// Farmingdale, Long Island: its own field is nearest, JFK the nearest hub.
	if a, km := s.Nearest(40.73, -73.44, Local); a == nil || a.IATA != "FRG" || km > 5 {
		t.Errorf("nearest of any size = %v at %.1f km, want FRG within 5", a, km)
	}
	a, km := s.Nearest(40.73, -73.44, Hub)
	if a == nil || a.IATA != "JFK" || math.Abs(km-30) > 5 {
		t.Errorf("nearest hub = %v at %.1f km, want JFK about 30 km away", a, km)
	}
	if a, _ := FromAirports(nil).Nearest(0, 0, Local); a != nil {
		t.Error("an empty set found an airport")
	}
}

// TestCodecRoundTrip: what Encode writes, Load reads back unchanged,
// places to within the file's 0.0001 of a degree.
func TestCodecRoundTrip(t *testing.T) {
	want := FromAirports(sample())
	var buf bytes.Buffer
	if err := Encode(&buf, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got.Len() != want.Len() {
		t.Fatalf("%d airports read back, want %d", got.Len(), want.Len())
	}
	for i, w := range want.All() {
		g := got.All()[i]
		if g.IATA != w.IATA || g.ICAO != w.ICAO || g.Size != w.Size || g.Metres != w.Metres ||
			g.Country != w.Country || g.City != w.City || g.Name != w.Name ||
			math.Abs(g.Lat-w.Lat) > 1e-4 || math.Abs(g.Lon-w.Lon) > 1e-4 {
			t.Errorf("airport %d read back as %+v, want %+v", i, g, w)
		}
	}
}

// TestLoadRejectsCorruptFiles: no data, a wrong magic, a file cut in
// half and a magic with nothing after it are errors, never a panic.
func TestLoadRejectsCorruptFiles(t *testing.T) {
	var buf bytes.Buffer
	if err := Encode(&buf, FromAirports(sample())); err != nil {
		t.Fatal(err)
	}
	good := buf.Bytes()
	for name, data := range map[string][]byte{
		"empty":       nil,
		"wrong magic": append([]byte("GEL1"), good[4:]...),
		"cut short":   good[:len(good)/2],
		"no body":     good[:4],
	} {
		if _, err := Load(data); err == nil {
			t.Errorf("%s: loaded without an error", name)
		}
	}
}

// TestEmbeddedList: the list built into OLLIN loads, is the size it should
// be, and has the airports everybody knows where they belong.
func TestEmbeddedList(t *testing.T) {
	s, err := Load(res.Airports)
	if err != nil {
		t.Fatal(err)
	}
	if s.Len() < 3000 || s.Len() > 6000 {
		t.Errorf("%d airports, want a few thousand", s.Len())
	}
	if s.Count(Hub) < 300 {
		t.Errorf("%d hubs, want hundreds", s.Count(Hub))
	}
	for code, at := range map[string][2]float64{
		"JFK": {40.64, -73.78}, "LHR": {51.47, -0.46}, "HND": {35.55, 139.78},
		"GRU": {-23.43, -46.47}, "SYD": {-33.95, 151.18}, "JNB": {-26.14, 28.25},
	} {
		a, ok := s.Find(code)
		if !ok {
			t.Errorf("%s is not in the list", code)
			continue
		}
		if a.Size != Hub || math.Abs(a.Lat-at[0]) > 0.1 || math.Abs(a.Lon-at[1]) > 0.1 {
			t.Errorf("%s is a %s at %.2f, %.2f; want a hub at %.2f, %.2f", code, a.Size, a.Lat, a.Lon, at[0], at[1])
		}
	}
	for _, a := range s.All() {
		if len(a.IATA) != 3 || a.Name == "" || math.Abs(a.Lat) > 90 || math.Abs(a.Lon) > 180 {
			t.Fatalf("a bad airport in the list: %+v", a)
		}
	}
}
