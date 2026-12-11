// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Look Tool: tests
//
// /look over a real layer set and a real record of ruin, with the app's
// view supplied by hand.

package systemtools

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/CruzCortes/OLLIN/internal/tools/effects"
	world "github.com/CruzCortes/OLLIN/internal/world/core"
	"github.com/CruzCortes/OLLIN/internal/world/ruin"
)

// lookAt runs /look and gives back its one-line summary and its report.
func lookAt(t *testing.T, l *Look) (summary string, report string) {
	t.Helper()
	res, err := l.Execute(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Effects) != 1 {
		t.Fatalf("%d effects, want only the report", len(res.Effects))
	}
	page, ok := res.Effects[0].(effects.ShowTextEffect)
	if !ok {
		t.Fatalf("effect is %T: /look must change nothing", res.Effects[0])
	}
	return res.Text, strings.Join(page.Lines, "\n")
}

// TestLookReportsWhatIsShowing: an untouched world, then layers, a marked
// place, an earthquake and a flight, then many earthquakes, then the title
// screen; and it takes no argument.
func TestLookReportsWhatIsShowing(t *testing.T) {
	layers := world.NewSet()
	layers.Register(world.Layer{ID: "daynight", Title: "Day/night cycle"})
	layers.Register(world.Layer{ID: "faults", Title: "Fault lines",
		Variants: []world.Variant{{Name: "main", Title: "plate boundaries only"}}})
	state := ruin.New()
	eyes := &Eyes{}
	l := NewLook(eyes, layers, state)
	start := time.Unix(1_700_000_000, 0)
	l.now = func() time.Time { return start.Add(30 * time.Second) }

	// An untouched world, zoomed out.
	eyes.Set(Sight{Ready: true, Lat: 20, Lon: -100, Zoom: 1, MaxZoom: 20, Place: "Mexico"})
	summary, report := lookAt(t, l)
	for _, want := range []string{
		"view:     centre 20.00, -100.00   zoom 1.0 of 20   showing the whole near side",
		"place:    Mexico",
		"layers:   on: none   off: daynight, faults",
		"quakes:   none",
		"waves:    none",
		"moving:   nothing",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report lacks %q:\n%s", want, report)
		}
	}
	if strings.Contains(report, "undo:") || strings.Contains(report, "damage:") {
		t.Errorf("an untouched world offers something to undo:\n%s", report)
	}
	if strings.Contains(summary, "\n") || !strings.Contains(summary, "quakes: 0") {
		t.Errorf("summary = %q, want one line", summary)
	}

	// Layers on, a place marked, an earthquake, a flight.
	layers.SetOn("faults", true)
	layers.SetVariant("faults", "main")
	state.AddQuake(35.9, -120.4, 7.8, start)
	eyes.Set(Sight{Ready: true, Lat: 36.2, Lon: -119.8, Zoom: 9, MaxZoom: 20, WidthKm: 2312, HeightKm: 1417,
		Place: "California", Marked: "California", Flying: true, World: 7_000_000_000, Affected: 1200, Dead: 30})
	_, report = lookAt(t, l)
	for _, want := range []string{
		"showing about 2,300 x 1,400 km",
		"layers:   on: faults -main (plate boundaries only)   off: daynight",
		"marked:   California is outlined",
		"quakes:   1 on the map",
		"M7.8 at 35.90, -120.40   30 s ago",
		"damage:   scars 1   people in the ruins 1,200   lost (estimated) 30 of 7,000,000,000",
		"moving:   the camera is in flight",
		"/world=off hides every layer",
		"/destruction=reset clears",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("report lacks %q:\n%s", want, report)
		}
	}

	// Many earthquakes: counted in full, listed in part.
	for i := 0; i < 20; i++ {
		state.AddQuake(float64(i), 10, 4, start)
	}
	_, report = lookAt(t, l)
	if !strings.Contains(report, "21 on the map") || strings.Count(report, "M4.0 at") != latestShown {
		t.Errorf("21 earthquakes: want all counted and %d listed:\n%s", latestShown, report)
	}

	eyes.Set(Sight{})
	if _, report = lookAt(t, l); !strings.Contains(report, "screen:   title screen") {
		t.Errorf("the title screen is not mentioned:\n%s", report)
	}
	if res, _ := l.Execute(context.Background(), []string{"x"}); len(res.Effects) != 0 || !strings.Contains(res.Text, "usage") {
		t.Errorf("an argument -> %q", res.Text)
	}
}
