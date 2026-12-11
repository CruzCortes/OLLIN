// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Focus Tool: tests
//
// /focus over a small made-up world: every way of writing a place, what is
// refused, and flags as the command grammar hands them over.

package maptools

import (
	"context"
	"strings"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// focusGaz knows three countries (the United States, France, Georgia) and
// two states of the first: Colorado and Georgia.
type focusGaz struct{}

func (focusGaz) Find(parts []string) (geo.Feature, bool) {
	usa := geo.Feature{ID: "USA", Name: "United States of America"}
	switch q := strings.ToLower(parts[0]); {
	case len(parts) == 1 && (q == "usa" || strings.HasPrefix("united states of america", q)):
		return usa, true
	case len(parts) == 1 && (q == "france" || q == "georgia"):
		return geo.Feature{ID: strings.ToUpper(q[:3]), Name: strings.ToUpper(q[:1]) + q[1:], BBox: [4]float64{-5, 42, 8, 51}, Centroid: [2]float64{2.5, 46.5}}, true
	case len(parts) == 2 && (q == "usa" || q == "united states of america"):
		for _, s := range []geo.Feature{
			{ID: "US-CO", Name: "Colorado", BBox: [4]float64{-109, 37, -102, 41}, Centroid: [2]float64{-105.5, 39}},
			{ID: "US-GA", Name: "Georgia", BBox: [4]float64{-85.6, 30.4, -80.8, 35}, Centroid: [2]float64{-83.4, 32.7}},
		} {
			if strings.HasPrefix(strings.ToLower(s.Name), strings.ToLower(parts[1])) {
				return s, true
			}
		}
	}
	return geo.Feature{}, false
}

// focusCities knows Denver and Paris, and Bavaria as a state.
type focusCities struct{}

func (focusCities) City(name string, state *geo.Feature) (float64, float64, string, bool) {
	if strings.EqualFold(name, "denver") && (state == nil || state.Name == "Colorado") {
		return 39.74, -104.99, "Denver, Colorado", true
	}
	if strings.EqualFold(name, "paris") && state != nil && state.Name == "France" {
		return 48.85, 2.35, "Paris, France", true
	}
	return 0, 0, "", false
}

func (focusCities) State(name string) (geo.Feature, bool) {
	if strings.EqualFold(name, "bavaria") {
		return geo.Feature{ID: "DE-BY", Name: "Bavaria", BBox: [4]float64{9, 47.3, 13.8, 50.6}, Centroid: [2]float64{11.4, 48.9}}, true
	}
	return geo.Feature{}, false
}

// focusGround has terrain for the contiguous United States only.
type focusGround struct{}

func (focusGround) Covers(lat, lon float64) bool {
	return lat > 24 && lat < 50 && lon > -125 && lon < -66
}

// TestFocusPlaces: places by name and by position, the span a state is
// framed at, the mistakes that are refused, and flags with and without a
// place.
func TestFocusPlaces(t *testing.T) {
	tool := NewFocus(focusGaz{}, focusCities{}, focusGround{})
	run := func(args ...string) (string, *effects.FocusEffect) {
		t.Helper()
		res, err := tool.Execute(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Effects) == 0 {
			return res.Text, nil
		}
		ef := res.Effects[0].(effects.FocusEffect)
		return res.Text, &ef
	}

	for _, c := range []struct {
		args  []string
		label string
		lat   float64
	}{
		{[]string{"denver", "colorado", "usa"}, "Denver, Colorado", 39.74},
		{[]string{"denver", "colorado"}, "Denver, Colorado", 39.74},
		{[]string{"denver"}, "Denver, Colorado", 39.74},
		{[]string{"colorado", "usa"}, "Colorado", 39},
		{[]string{"colorado"}, "Colorado", 39},
		{[]string{"georgia"}, "Georgia", 32.7}, // the state, not the country
		{[]string{"usa"}, "United States", 39.5},
		{[]string{"france"}, "France", 46.5}, // any country
		{[]string{"paris", "france"}, "Paris, France", 48.85},
		{[]string{"bavaria"}, "Bavaria", 48.9}, // a state named by one country only
		{[]string{"40.7", "-74.0"}, "40.7, -74.0", 40.7},
	} {
		text, ef := run(c.args...)
		if ef == nil || !ef.Move || ef.Label != c.label || ef.Lat != c.lat || ef.SpanKm <= 0 {
			t.Errorf("%v -> %q, %+v", c.args, text, ef)
		}
	}
	if _, ef := run("colorado"); ef.SpanKm < 600 || ef.SpanKm > 1200 {
		t.Errorf("Colorado is framed %v km across", ef.SpanKm)
	}

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"lyon", "france"}, "no state or city called lyon in France"},
		{[]string{"48.8", "2.3"}, "No close-up data for that position"},
		{[]string{"95", "0"}, "not a position"},
		{[]string{"nan", "nan"}, "not a position"},
		{[]string{"atlantis", "colorado"}, "no city called atlantis in Colorado"},
		{[]string{"denver", "nowhere"}, "unknown state: nowhere"},
		{[]string{"atlantis"}, "unknown place"},
		{[]string{}, "usage:"},
		{[]string{"usa", "-wide"}, "unknown flag: -wide"},
		{[]string{"-gap=4"}, "unknown flag: -gap"},
		{[]string{"-track=maybe"}, "-track is on or off"},
	} {
		if text, ef := run(c.args...); ef != nil || !strings.Contains(text, c.want) {
			t.Errorf("%v -> %q (effect %v), want %q", c.args, text, ef != nil, c.want)
		}
	}

	// As the command grammar hands them over: "/focus -hide=labels.peaks"
	// arrives as a bare -hide and a stray "labels.peaks".
	if _, ef := run("labels.peaks", "-hide", "-track=off"); ef == nil || ef.Move || len(ef.Hide) != 2 || ef.Track != "off" {
		t.Errorf("/focus -hide=labels.peaks -track=off -> %+v", ef)
	}
	if _, ef := run("off", "-track"); ef == nil || ef.Off || ef.Track != "off" {
		t.Errorf("/focus -track=off -> %+v", ef)
	}
	if _, ef := run("off"); ef == nil || !ef.Off {
		t.Error("/focus=off did not ask to leave")
	}
	if _, ef := run("here", "-track"); ef == nil || !ef.Here || !ef.Move || ef.Track != "on" {
		t.Errorf("/focus=here -track -> %+v", ef)
	}
	_, ef := run("-hide=labels.lattice", "-show=peaks", "-track=off")
	if ef == nil || ef.Move || len(ef.Hide) != 2 || ef.Hide[1] != "lattice" || ef.Show[0] != "peaks" ||
		ef.Track != "off" {
		t.Errorf("flags alone -> %+v", ef)
	}
}
