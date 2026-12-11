// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Census: tests
//
// Run against the real countries and night lights: that nearly everybody
// is placed somewhere, that people follow the light, and that overlapping
// patches count each person once.

package census

import (
	"testing"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/world/sky"
	"github.com/CruzCortes/OLLIN/res"
)

// load makes a census from the countries and lights the app ships with.
func load(t testing.TB) *Census {
	t.Helper()
	countries, err := geo.LoadFeatures(res.Countries)
	if err != nil {
		t.Fatal(err)
	}
	lights, err := sky.LoadLights(res.Lights)
	if err != nil {
		t.Fatal(err)
	}
	if err := lights.AddDetail(res.LightsDetail); err != nil {
		t.Fatal(err)
	}
	return New(countries, lights)
}

// everything is a harm that damages every place and kills everyone.
func everything(lat, lon float64) (float64, float64) { return 1, 1 }

// TestEveryoneIsSomewhere: placing people by light loses almost nobody —
// counting the whole planet gives back the world's population.
func TestEveryoneIsSomewhere(t *testing.T) {
	c := load(t)
	if c.World() < 7e9 || c.World() > 9e9 {
		t.Fatalf("world population = %d", c.World())
	}
	toll := c.Count([]Patch{{0, 0, 180}}, everything)
	if missing := float64(c.World()-toll.Affected) / float64(c.World()); missing < 0 || missing > 0.01 {
		t.Errorf("counted %d of %d: %.2f%% unplaced, want under 1%%", toll.Affected, c.World(), missing*100)
	}
	if toll.Dead != toll.Affected {
		t.Errorf("dead = %d, affected = %d; harm said everyone dies", toll.Dead, toll.Affected)
	}
}

// TestPeopleFollowTheLights: a city holds millions, empty desert next to
// nobody, and all of France counts as France's population (at most a
// thousandth over, five in a hundred under), half of them dead when harm
// says half.
func TestPeopleFollowTheLights(t *testing.T) {
	c := load(t)
	paris := c.Count([]Patch{{48.86, 2.35, 0.5}}, everything).Affected
	sahara := c.Count([]Patch{{23.0, 10.0, 0.5}}, everything).Affected
	if paris < 2e6 {
		t.Errorf("around Paris: %d people, want millions", paris)
	}
	if sahara > paris/100 {
		t.Errorf("empty Sahara: %d people against %d round Paris", sahara, paris)
	}

	for i := range c.countries {
		if c.countries[i].Name != "France" {
			continue
		}
		f := &c.countries[i]
		whole := c.Count([]Patch{{46.5, 2.5, 12}}, func(lat, lon float64) (float64, float64) {
			if f.Contains(lon, lat) {
				return 1, 0.5
			}
			return 0, 0
		})
		if d := float64(whole.Affected-f.Pop) / float64(f.Pop); d > 0.001 || d < -0.05 {
			t.Errorf("all of France: %d people against a population of %d", whole.Affected, f.Pop)
		}
		if whole.Dead < whole.Affected*49/100 || whole.Dead > whole.Affected*51/100 {
			t.Errorf("dead = %d of %d, want half", whole.Dead, whole.Affected)
		}
	}
}

// TestNobodyIsCountedTwice: overlapping patches count each person once.
// Patches at a pole and across the antimeridian do not fail, Fiji is
// found across it, and a census without lights counts nobody.
func TestNobodyIsCountedTwice(t *testing.T) {
	c := load(t)
	once := c.Count([]Patch{{48.86, 2.35, 1}}, everything)
	twice := c.Count([]Patch{{48.86, 2.35, 1}, {48.86, 2.35, 1}, {48.9, 2.4, 0.5}}, everything)
	if once != twice || once.Affected == 0 {
		t.Errorf("one patch %+v, the same place three times %+v", once, twice)
	}
	// Patches that reach a pole or cross the antimeridian still work.
	for _, p := range []Patch{{89, 0, 5}, {-17.7, 178.0, 6}, {64, -179, 4}} {
		c.Count([]Patch{p}, everything)
	}
	if got := c.Count([]Patch{{-17.7, 178.0, 6}}, everything).Affected; got == 0 {
		t.Error("nobody found in Fiji, across the antimeridian")
	}
	if (New(nil, nil).Count([]Patch{{0, 0, 10}}, everything) != Toll{}) {
		t.Error("a census with no lights counted somebody")
	}
}
