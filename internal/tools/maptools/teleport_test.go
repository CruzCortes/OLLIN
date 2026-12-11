// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Teleport Tool: tests
//
// /tp over a stub gazetteer: the flight a place gives, the zoom limits for
// countries and states, mistakes, and the highlight flag.

package maptools

import (
	"context"
	"testing"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// stubGazetteer finds a feature by the first part of the place asked for
// and ignores the rest. A tool's needs come in through small interfaces
// like this one, so its tests need no real map data.
type stubGazetteer struct {
	features map[string]geo.Feature
}

func (s stubGazetteer) Find(parts []string) (geo.Feature, bool) {
	f, ok := s.features[parts[0]]
	return f, ok
}

// newStub knows Mexico and Durango.
func newStub() stubGazetteer {
	return stubGazetteer{features: map[string]geo.Feature{
		"mexico": {
			Name: "Mexico", Kind: "country",
			BBox:     [4]float64{-117.13, 14.54, -86.74, 32.72},
			Centroid: [2]float64{-102.58, 23.94},
		},
		"durango": {
			Name: "Durango", Kind: "state", Parent: "Mexico",
			BBox:     [4]float64{-107.22, 22.34, -102.47, 26.84},
			Centroid: [2]float64{-104.92, 24.93},
		},
	}}
}

// TestTeleportCountry: a country gives one flight, to its centroid, at a
// zoom within the limits for countries.
func TestTeleportCountry(t *testing.T) {
	tp := NewTeleport(newStub())
	res, err := tp.Execute(context.Background(), []string{"mexico"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if res.Text != "→ Mexico" {
		t.Errorf("text = %q, want → Mexico", res.Text)
	}
	if len(res.Effects) != 1 {
		t.Fatalf("effects = %d, want 1", len(res.Effects))
	}
	ef, ok := res.Effects[0].(effects.TeleportEffect)
	if !ok {
		t.Fatalf("effect type = %T, want TeleportEffect", res.Effects[0])
	}
	if ef.Lat != 23.94 || ef.Lon != -102.58 {
		t.Errorf("target = (%.2f, %.2f), want (23.94, -102.58)", ef.Lat, ef.Lon)
	}
	if ef.Zoom < fitMinZoom || ef.Zoom > fitMaxZoom {
		t.Errorf("zoom %.2f outside [%.1f, %.1f]", ef.Zoom, fitMinZoom, fitMaxZoom)
	}
}

// TestTeleportStateZoomFloor: a state is never fitted below the zoom at
// which states are drawn, and is labelled with its country.
func TestTeleportStateZoomFloor(t *testing.T) {
	tp := NewTeleport(newStub())
	res, _ := tp.Execute(context.Background(), []string{"durango"})
	ef := res.Effects[0].(effects.TeleportEffect)
	if ef.Zoom < fitMinStateZoom {
		t.Errorf("state zoom %.2f below floor %.1f (states layer would be hidden)",
			ef.Zoom, fitMinStateZoom)
	}
	if ef.Label != "Durango, Mexico" {
		t.Errorf("label = %q, want Durango, Mexico", ef.Label)
	}
}

// TestTeleportRecoverableFailures: no place and an unknown place are
// answered in words, with no error and no effect.
func TestTeleportRecoverableFailures(t *testing.T) {
	tp := NewTeleport(newStub())

	res, err := tp.Execute(context.Background(), nil)
	if err != nil || res.Text != "usage: "+tp.Usage() {
		t.Errorf("no args -> (%q, %v), want usage text and nil error", res.Text, err)
	}

	res, err = tp.Execute(context.Background(), []string{"atlantis"})
	if err != nil {
		t.Fatalf("unknown place must not error: %v", err)
	}
	if res.Text != "unknown place: atlantis" || len(res.Effects) != 0 {
		t.Errorf("unknown place -> (%q, %d effects), want message and no effects",
			res.Text, len(res.Effects))
	}
}

// TestTeleportStateMayZoomAllTheWayIn: a small state is fitted up to the
// states' limit, a wider one at the zoom that fits it, and a tiny country
// still stops at the countries' limit.
func TestTeleportStateMayZoomAllTheWayIn(t *testing.T) {
	g := newStub()
	g.features["indiana"] = geo.Feature{
		Name: "Indiana", Kind: "state", Parent: "United States of America",
		BBox:     [4]float64{-88.10, 37.77, -84.78, 41.76},
		Centroid: [2]float64{-86.28, 39.92},
	}
	g.features["wide"] = geo.Feature{ // six degrees across: fits at 15
		Name: "Wide", Kind: "state", Parent: "Mexico",
		BBox:     [4]float64{-100, 30, -94, 36},
		Centroid: [2]float64{-97, 33},
	}
	g.features["monaco"] = geo.Feature{
		Name: "Monaco", Kind: "country",
		BBox:     [4]float64{7.40, 43.72, 7.44, 43.75},
		Centroid: [2]float64{7.42, 43.74},
	}
	tp := NewTeleport(g)

	res, _ := tp.Execute(context.Background(), []string{"indiana"})
	if z := res.Effects[0].(effects.TeleportEffect).Zoom; z != fitMaxStateZoom {
		t.Errorf("Indiana zoom = %.2f, want the full %.1f", z, fitMaxStateZoom)
	}
	res, _ = tp.Execute(context.Background(), []string{"wide"})
	if z := res.Effects[0].(effects.TeleportEffect).Zoom; z != 15 {
		t.Errorf("a six-degree state's zoom = %.2f, want it fitted at 15", z)
	}
	res, _ = tp.Execute(context.Background(), []string{"monaco"})
	if z := res.Effects[0].(effects.TeleportEffect).Zoom; z != fitMaxZoom {
		t.Errorf("a tiny country's zoom = %.2f, want it unchanged at %.1f", z, fitMaxZoom)
	}
}

// TestTeleportHighlightFlag: the highlight follows the teleport only with
// -highlight or -ha, and an unknown flag is refused with no effect.
func TestTeleportHighlightFlag(t *testing.T) {
	tp := NewTeleport(newStub())

	res, _ := tp.Execute(context.Background(), []string{"durango"})
	if len(res.Effects) != 1 {
		t.Fatalf("without the flag: %d effects, want only the teleport", len(res.Effects))
	}

	res, _ = tp.Execute(context.Background(), []string{"durango", "-highlight"})
	if len(res.Effects) != 2 {
		t.Fatalf("with the flag: %d effects, want teleport and highlight", len(res.Effects))
	}
	if _, ok := res.Effects[0].(effects.TeleportEffect); !ok {
		t.Errorf("first effect = %T, want the teleport", res.Effects[0])
	}
	hl, ok := res.Effects[1].(effects.HighlightEffect)
	if !ok || len(hl.Place) != 1 || hl.Place[0] != "durango" {
		t.Errorf("second effect = %#v, want a highlight of durango", res.Effects[1])
	}

	res, _ = tp.Execute(context.Background(), []string{"durango", "-ha"})
	if len(res.Effects) != 2 {
		t.Errorf("with -ha: %d effects, want teleport and highlight", len(res.Effects))
	}

	res, _ = tp.Execute(context.Background(), []string{"durango", "-fill"})
	if len(res.Effects) != 0 || res.Text != "unknown flag: -fill   usage: "+tp.Usage() {
		t.Errorf("unknown flag -> (%q, %d effects), want a message and no effects", res.Text, len(res.Effects))
	}
}
