// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Destruction Tool: tests
//
// /destruction over a stub gazetteer: the effects each disaster asks for,
// where the view goes, and the mistakes that are refused.

package ruintools

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// stubGazetteer finds a feature by its parts joined with commas.
type stubGazetteer map[string]geo.Feature

func (s stubGazetteer) Find(parts []string) (geo.Feature, bool) {
	f, ok := s[strings.Join(parts, ",")]
	return f, ok
}

// newTool is /destruction over a gazetteer that knows Oaxaca.
func newTool() *Destruction {
	return NewDestruction(stubGazetteer{
		"mexico,oaxaca": {Name: "Oaxaca", Kind: "state", Parent: "Mexico", Centroid: [2]float64{-96.7, 17.0}},
	})
}

// run executes a new tool and gives back its text and effects.
func run(t *testing.T, args ...string) (string, []effects.Effect) {
	t.Helper()
	res, err := newTool().Execute(context.Background(), args)
	if err != nil {
		t.Fatalf("Execute(%v): %v", args, err)
	}
	return res.Text, res.Effects
}

// TestQuakeHere: with no place, or here, the earthquake is where the view
// is and no flight goes with it.
func TestQuakeHere(t *testing.T) {
	for _, args := range [][]string{{"quake"}, {"quake", "here"}, {"earthquake", "current"}} {
		text, effs := run(t, args...)
		if len(effs) != 1 {
			t.Fatalf("%v: %d effects, want only the earthquake (no flight)", args, len(effs))
		}
		q, ok := effs[0].(effects.QuakeEffect)
		if !ok || !q.Here || q.Magnitude != 7 {
			t.Errorf("%v: effect = %#v, want an M7 earthquake here", args, effs[0])
		}
		if text != "M7.0 earthquake → here" {
			t.Errorf("%v: text = %q", args, text)
		}
	}
}

// TestQuakeAtAPlace: a named place gives a flight there, then the
// earthquake.
func TestQuakeAtAPlace(t *testing.T) {
	text, effs := run(t, "quake", "mexico", "oaxaca", "-mag=7.5")
	if text != "M7.5 earthquake → Oaxaca, Mexico" {
		t.Errorf("text = %q", text)
	}
	if len(effs) != 2 {
		t.Fatalf("%d effects, want the flight then the earthquake", len(effs))
	}
	tp, ok := effs[0].(effects.TeleportEffect)
	if !ok || tp.Lat != 17.0 || tp.Lon != -96.7 || tp.Zoom < watchMinZoom || tp.Zoom > watchMaxZoom {
		t.Errorf("first effect = %#v, want a flight to Oaxaca", effs[0])
	}
	q, ok := effs[1].(effects.QuakeEffect)
	if !ok || q.Here || q.Lat != 17.0 || q.Lon != -96.7 || q.Magnitude != 7.5 {
		t.Errorf("second effect = %#v, want an M7.5 earthquake in Oaxaca", effs[1])
	}
}

// TestQuakeAtCoordinates: a position is named the way people write one, and
// a larger earthquake is watched from further back.
func TestQuakeAtCoordinates(t *testing.T) {
	text, effs := run(t, "quake", "-33.4", "-70.6", "-mag=9")
	if text != "M9.0 earthquake → 33.4°S 70.6°W" || len(effs) != 2 {
		t.Fatalf("(%q, %d effects), want a named position and two effects", text, len(effs))
	}
	if q := effs[1].(effects.QuakeEffect); q.Lat != -33.4 || q.Lon != -70.6 {
		t.Errorf("epicentre = (%.1f, %.1f)", q.Lat, q.Lon)
	}
	_, small := run(t, "quake", "-33.4", "-70.6", "-mag=5")
	if big, sm := effs[0].(effects.TeleportEffect).Zoom, small[0].(effects.TeleportEffect).Zoom; big >= sm {
		t.Errorf("zoom for M9 = %.1f, for M5 = %.1f; want the larger one seen from further out", big, sm)
	}
}

// TestReset: reset asks for one thing, the world put back.
func TestReset(t *testing.T) {
	text, effs := run(t, "reset")
	if len(effs) != 1 || text == "" {
		t.Fatalf("(%q, %d effects), want one restore", text, len(effs))
	}
	if _, ok := effs[0].(effects.RestoreEffect); !ok {
		t.Errorf("effect = %T, want RestoreEffect", effs[0])
	}
}

// TestRecoverableMistakes: what the user got wrong is answered in words,
// with no effect.
func TestRecoverableMistakes(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{nil, "usage: "},
		{[]string{"meteor"}, "unknown disaster: meteor"},
		{[]string{"quake", "atlantis"}, "unknown place: atlantis"},
		{[]string{"quake", "95", "10"}, "unknown place: 95, 10"},
		{[]string{"quake", "-mag=huge"}, "-mag wants a number"},
		{[]string{"quake", "-mag=11"}, "-mag wants a number"},
		{[]string{"quake", "-size=big"}, "unknown flag: -size"},
		{[]string{"nuke", "-mag=3"}, "unknown flag: -mag"},
		{[]string{"reset", "now"}, "reset takes nothing else"},
	}
	for _, c := range cases {
		text, effs := run(t, c.args...)
		if !strings.HasPrefix(text, c.want) || len(effs) != 0 {
			t.Errorf("%v -> (%q, %d effects), want %q... and no effects", c.args, text, len(effs), c.want)
		}
	}
}

// TestNuke: the target, launch site and size of a strike, by name, by
// position and by default, and what is refused.
func TestNuke(t *testing.T) {
	tool := NewDestruction(stubGazetteer{
		"france":      {Name: "France", Kind: "country", Centroid: [2]float64{2.2, 46.2}},
		"usa,arizona": {Name: "Arizona", Kind: "state", Parent: "United States of America", Centroid: [2]float64{-111.7, 34.3}},
	})
	exec := func(args ...string) (string, []effects.Effect) {
		t.Helper()
		res, err := tool.Execute(context.Background(), args)
		if err != nil {
			t.Fatalf("Execute(%v): %v", args, err)
		}
		return res.Text, res.Effects
	}

	// From where the user is looking, the default size.
	text, effs := exec("nuke", "france")
	if text != "Nuke (medium) → France" || len(effs) != 1 {
		t.Fatalf("(%q, %d effects)", text, len(effs))
	}
	k := effs[0].(effects.StrikeEffect)
	if !k.FromHere || k.Here || k.Lat != 46.2 || k.Lon != 2.2 || k.Km != 80 {
		t.Errorf("effect = %+v, want a medium strike on France from here", k)
	}

	// Launch site and size, in either order.
	text, effs = exec("nuke", "france", "-size=huge", "-from=usa.arizona")
	if text != "Nuke (huge) → France   from Arizona, United States of America" || len(effs) != 1 {
		t.Fatalf("(%q, %d effects)", text, len(effs))
	}
	k = effs[0].(effects.StrikeEffect)
	if k.FromHere || k.FromLat != 34.3 || k.FromLon != -111.7 || k.Km != 500 {
		t.Errorf("effect = %+v, want a huge strike launched from Arizona", k)
	}

	// Positions on both ends; aliases for sizes; here as a target.
	_, effs = exec("nuke", "48.9", "2.3", "-from=33.4:-112.1", "-size=bigboy")
	k = effs[0].(effects.StrikeEffect)
	if k.Lat != 48.9 || k.Lon != 2.3 || k.FromLat != 33.4 || k.FromLon != -112.1 || k.Km != 200 {
		t.Errorf("effect = %+v, want positions at both ends and the big size", k)
	}
	text, effs = exec("nuke", "-from=here")
	if k = effs[0].(effects.StrikeEffect); !k.Here || !k.FromHere || text != "Nuke (medium) → here" {
		t.Errorf("(%q, %+v), want a strike here from here", text, k)
	}

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"nuke", "atlantis"}, "unknown place: atlantis"},
		{[]string{"nuke", "france", "-size=planet"}, "-size wants one of: small, medium, big, huge"},
		{[]string{"nuke", "france", "-from=mordor"}, "unknown launch site: mordor"},
		{[]string{"nuke", "france", "-mag=7"}, "unknown flag: -mag"},
	} {
		text, effs := exec(c.args...)
		if !strings.HasPrefix(text, c.want) || len(effs) != 0 {
			t.Errorf("%v -> (%q, %d effects), want %q... and no effects", c.args, text, len(effs), c.want)
		}
	}
}

// TestQuakeThatStaysOrWaits: -stay sends no flight; -after puts the
// earthquake off and stays as well, so a list given at once plays in
// order without the view chasing it.
func TestQuakeThatStaysOrWaits(t *testing.T) {
	d := newTool()
	one := func(args ...string) (string, effects.QuakeEffect) {
		t.Helper()
		res, err := d.Execute(context.Background(), args)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Effects) != 1 {
			t.Fatalf("%v -> %d effects (%q), want the earthquake alone", args, len(res.Effects), res.Text)
		}
		q, ok := res.Effects[0].(effects.QuakeEffect)
		if !ok {
			t.Fatalf("%v -> %T", args, res.Effects[0])
		}
		return res.Text, q
	}

	text, q := one("quake", "17.0", "-96.7", "-mag=5", "-stay")
	if !q.Stay || q.After != 0 || q.Lat != 17 || q.Lon != -96.7 || strings.Contains(text, " in ") {
		t.Errorf("-stay -> %+v, %q", q, text)
	}
	text, q = one("quake", "17.0", "-96.7", "-mag=5", "-after=2.5")
	if !q.Stay || q.After != 2500*time.Millisecond || !strings.HasSuffix(text, "in 2.5 s") {
		t.Errorf("-after=2.5 -> %+v, %q", q, text)
	}
	if _, q = one("quake", "-after=4"); !q.Here || q.After != 4*time.Second {
		t.Errorf("here -after=4 -> %+v", q)
	}
	if _, q = one("quake", "17.0", "-96.7", "-after=0"); !q.Stay || q.After != 0 {
		t.Errorf("-after=0 -> %+v", q)
	}

	for args, want := range map[string]string{
		"quake 17,-96 -after=soon":  "-after wants seconds",
		"quake 17,-96 -after=-1":    "-after wants seconds",
		"quake 17,-96 -after=99999": "-after wants seconds",
		"quake 17,-96 -stay=yes":    "-stay takes no value",
	} {
		res, _ := d.Execute(context.Background(), strings.Fields(strings.ReplaceAll(args, ",", " ")))
		if len(res.Effects) != 0 || !strings.Contains(res.Text, want) {
			t.Errorf("%q -> %q, %d effects; want %q and none", args, res.Text, len(res.Effects), want)
		}
	}
}

// TestReadoutSwitch: readout takes on or off and nothing else.
func TestReadoutSwitch(t *testing.T) {
	d := newTool()
	for args, want := range map[string]effects.Effect{
		"readout off": effects.ReadoutEffect{},
		"readout ON":  effects.ReadoutEffect{On: true},
	} {
		res, _ := d.Execute(context.Background(), strings.Fields(args))
		if len(res.Effects) != 1 || res.Effects[0] != want {
			t.Errorf("%q -> %v (%q)", args, res.Effects, res.Text)
		}
	}
	for _, args := range []string{"readout", "readout maybe", "readout off now", "readout off -x"} {
		res, _ := d.Execute(context.Background(), strings.Fields(args))
		if len(res.Effects) != 0 || !strings.Contains(res.Text, "on") {
			t.Errorf("%q -> %q, %d effects", args, res.Text, len(res.Effects))
		}
	}
}
