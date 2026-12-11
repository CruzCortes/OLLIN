// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Geocoder: tests
//
// Run against the real outlines the app embeds: positions named as a
// city, a country, a state or an ocean; names found as a person types
// them; and identifiers from data files, where nothing may be guessed.

package geocode

import (
	"testing"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/res"
)

// newLocator is a locator over the outlines the app embeds.
func newLocator(t *testing.T) *Locator {
	t.Helper()
	world, err := geo.LoadFeatures(res.Countries)
	if err != nil {
		t.Fatalf("load countries: %v", err)
	}
	states, err := geo.LoadFeatures(res.States)
	if err != nil {
		t.Fatalf("load states: %v", err)
	}
	return New(world, states)
}

// TestLocateCity: a point at a major city takes the city's name.
func TestLocateCity(t *testing.T) {
	l := newLocator(t)
	if got := l.Locate(35.68, 139.69, 1.0); got != "Tokyo" {
		t.Errorf("Tokyo coords -> %q, want Tokyo", got)
	}
	if got := l.Locate(51.51, -0.13, 1.0); got != "London" {
		t.Errorf("London coords -> %q, want London", got)
	}
}

// TestLocateOcean: open water is named by its ocean.
func TestLocateOcean(t *testing.T) {
	l := newLocator(t)
	if got := l.Locate(0, -150, 1.0); got != "Pacific Ocean" {
		t.Errorf("mid-Pacific -> %q, want Pacific Ocean", got)
	}
	if got := l.Locate(0, -30, 1.0); got != "Atlantic Ocean" {
		t.Errorf("mid-Atlantic -> %q, want Atlantic Ocean", got)
	}
}

// TestLocateCountry: land far from any listed city takes its country's
// name.
func TestLocateCountry(t *testing.T) {
	l := newLocator(t)
	// Central Australia: Sydney, the nearest listed city, is about 18° away.
	if got := l.Locate(-25.0, 134.0, 1.0); got != "Australia" {
		t.Errorf("central Australia -> %q, want Australia", got)
	}
}

// TestLocateStateWhenZoomedIn: a state is named only from the zoom at
// which states are drawn.
func TestLocateStateWhenZoomedIn(t *testing.T) {
	l := newLocator(t)
	if got := l.Locate(36.7, -119.7, 3.0); got != "California" {
		t.Errorf("central California (zoom 3) -> %q, want California", got)
	}
	if got := l.Locate(36.7, -119.7, 1.0); got == "California" {
		t.Errorf("central California (zoom 1) -> %q, should not be the state", got)
	}

	// States exist beyond the US: central Jalisco, zoomed in, resolves to a
	// state (not the country, not empty).
	zoomed := l.Locate(20.6, -103.5, 3.0)
	if zoomed == "" || zoomed == "Mexico" {
		t.Errorf("central Mexico (zoom 3) -> %q, want a Mexican state", zoomed)
	}
}

// TestFindCountry: a country is found by name, alias or three-letter code,
// whatever the case.
func TestFindCountry(t *testing.T) {
	l := newLocator(t)
	cases := []struct {
		query, wantName string
	}{
		{"mexico", "Mexico"},
		{"Mexico", "Mexico"},
		{"usa", "United States of America"},
		{"united states", "United States of America"},
		{"uk", "United Kingdom"},
		{"fra", "France"}, // by three-letter code
	}
	for _, c := range cases {
		f, ok := l.Find([]string{c.query})
		if !ok || f.Name != c.wantName {
			t.Errorf("Find(%q) -> (%q, %v), want %q", c.query, f.Name, ok, c.wantName)
		}
	}
}

// TestFindState: a state is found within its country, by name or code.
func TestFindState(t *testing.T) {
	l := newLocator(t)
	cases := []struct {
		country, state, wantName, wantParent string
	}{
		{"mexico", "durango", "Durango", "Mexico"},
		{"usa", "indiana", "Indiana", "United States of America"},
		{"usa", "US-CA", "California", "United States of America"},
	}
	for _, c := range cases {
		f, ok := l.Find([]string{c.country, c.state})
		if !ok || f.Name != c.wantName || f.Parent != c.wantParent {
			t.Errorf("Find(%q, %q) -> (%q/%q, %v), want %q/%q",
				c.country, c.state, f.Name, f.Parent, ok, c.wantName, c.wantParent)
		}
		if f.Kind != "state" {
			t.Errorf("Find(%q, %q) kind = %q, want state", c.country, c.state, f.Kind)
		}
	}
}

// TestFindUnknown: a name nothing answers to finds nothing.
func TestFindUnknown(t *testing.T) {
	l := newLocator(t)
	if _, ok := l.Find([]string{"atlantis"}); ok {
		t.Error("Find(atlantis) should not match")
	}
	if _, ok := l.Find([]string{"mexico", "narnia"}); ok {
		t.Error("Find(mexico, narnia) should not match")
	}
	if _, ok := l.Find(nil); ok {
		t.Error("Find(nil) should not match")
	}
}

// TestRegion: an identifier names one place exactly, or none.
func TestRegion(t *testing.T) {
	l := newLocator(t)
	for id, want := range map[string]string{
		"usa": "United States of America", "USA": "United States of America", "us": "United States of America",
		"MX": "Mexico", "mex": "Mexico", "France": "France", " de ": "Germany",
		"US-CA": "California", "mx-oax": "Oaxaca", "usa,texas": "Texas", "mexico.oaxaca": "Oaxaca",
		"Texas": "Texas",
		// A name with a separator of its own is still a name.
		"Dem. Rep. Congo": "Dem. Rep. Congo", "dominican rep.": "Dominican Rep.",
	} {
		f, ok := l.Region(id)
		if !ok || f.Name != want {
			t.Errorf("Region(%q) = %v %v, want %s", id, f, ok, want)
		}
	}
	// Nothing is guessed from a beginning, and nothing from nothing.
	for _, id := range []string{"", "indo", "mexi", "usa,", "atlantis", "usa,oaxaca"} {
		if f, ok := l.Region(id); ok {
			t.Errorf("Region(%q) found %s", id, f.Name)
		}
	}
	// The pointer is the locator's own: the same place is the same pointer.
	a, _ := l.Region("US-CA")
	b, _ := l.Region("usa,california")
	if a != b {
		t.Error("one state, two pointers")
	}
}
