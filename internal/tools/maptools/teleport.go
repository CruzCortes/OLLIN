// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Teleport Tool
//
// /tp — teleports (animates) the globe to a country or state:
//
//   /tp=mexico            country
//   /tp=mexico,durango    country,state
//   /tp=usa,indiana       aliases resolve ("usa" -> United States of America)
//   /tp=usa,indiana -highlight
//                         the same, and the place is made to stand out
//                         until the globe is next moved or zoomed
//   /tp=usa,indiana -ha   short for -highlight ("highlight area")
//
// Resolves the place through a Gazetteer (implemented by geocode.Locator),
// then computes a zoom-to-fit from the feature's bounding box so the target
// fills a good portion of the view. States clamp above the states layer's
// MinZoom (2.5) so their borders are visible on arrival, and may zoom all
// the way in: a state is small, and fitting it takes far more zoom than
// fitting a country. The returned TeleportEffect carries only the
// destination; the TUI owns the animation (current position, easing,
// cancellation).
//
// maptools is the domain folder for map & navigation tools.

package maptools

import (
	"context"
	"math"
	"strings"

	"github.com/CruzCortes/OLLIN/internal/geo"
	"github.com/CruzCortes/OLLIN/internal/tools/core"
	"github.com/CruzCortes/OLLIN/internal/tools/effects"
)

// Gazetteer resolves place-name parts (country[, state]) to a feature.
// geocode.Locator implements this.
type Gazetteer interface {
	Find(parts []string) (geo.Feature, bool)
}

// Zoom-to-fit tuning. fitK / angular-span-degrees gives a zoom where the
// feature fills roughly 60% of the view; clamps keep tiny features sane.
const (
	fitK            = 90.0
	fitMinZoom      = 1.0
	fitMaxZoom      = 8.0  // countries
	fitMinStateZoom = 2.6  // just above the states layer MinZoom (2.5)
	fitMaxStateZoom = 20.0 // states: as far in as the globe goes (tui maxZoom)
)

// flagHighlight makes the place stand out on arrival; flagHighlightShort
// is the same flag, quicker to type ("highlight area"). Not "-h": that
// means help nearly everywhere.
const (
	flagHighlight      = "highlight"
	flagHighlightShort = "ha"
)

// Teleport is the /tp tool.
type Teleport struct {
	gaz Gazetteer
}

// NewTeleport creates the /tp tool backed by a gazetteer.
func NewTeleport(g Gazetteer) *Teleport {
	return &Teleport{gaz: g}
}

// Name, Description, Usage and Examples describe the tool (core.Tool).
func (t *Teleport) Name() string { return "tp" }

func (t *Teleport) Description() string {
	return "Teleport the globe to a country or state, animating from the current view. Add -highlight (short: -ha) to make the place stand out until the globe is next moved."
}

func (t *Teleport) Usage() string { return "/tp=<country>[,<state>] [-highlight | -ha]" }

// Advice is for an AI agent showing someone a place.
func (t *Teleport) Advice() []string {
	return []string{
		"Say where you are going and why before the flight, and one line about the place once there (/say).",
		"Add -highlight when the question is \"where is X\": the outline is the answer.",
		"The highlight goes away at the next move. For several places in turn, put them in one `ollin play`; each flight lands before the next starts.",
		"There is no zoom command. A country zooms to fit; for the widest view fly to a very large country.",
	}
}

func (t *Teleport) Examples() []string {
	return []string{"/tp=mexico", "/tp=mexico,durango", "/tp=usa,indiana", "/tp=usa,indiana -highlight", "/tp=usa,indiana -ha"}
}

/**
 * Execute - Finds the place and asks for the flight to it
 *
 * With -highlight a HighlightEffect follows the TeleportEffect. What the
 * user can fix (no place, an unknown place or flag) is said in
 * Result.Text.
 *
 * @param args - The place, country first, and any flags
 * @returns core.Result - The outcome line and the effects to apply
 * @returns error - Always nil
 */
func (t *Teleport) Execute(_ context.Context, args []string) (core.Result, error) {
	args, flags := core.SplitFlags(args)
	if len(args) == 0 {
		return core.Result{Text: "usage: " + t.Usage()}, nil
	}
	if bad := flags.Unknown(flagHighlight, flagHighlightShort); bad != "" {
		return core.Result{Text: "unknown flag: " + bad + "   usage: " + t.Usage()}, nil
	}

	f, ok := t.gaz.Find(args)
	if !ok {
		return core.Result{Text: "unknown place: " + strings.Join(args, ", ")}, nil
	}

	label := f.Name
	if f.Parent != "" {
		label = f.Name + ", " + f.Parent
	}

	effs := []effects.Effect{effects.TeleportEffect{
		Lat:   f.Centroid[1],
		Lon:   f.Centroid[0],
		Zoom:  fitZoom(f),
		Label: label,
	}}
	if flags.Has(flagHighlight) || flags.Has(flagHighlightShort) {
		effs = append(effs, effects.HighlightEffect{Place: args, Label: label})
	}
	return core.Result{Text: "→ " + label, Effects: effs}, nil
}

/**
 * fitZoom - The zoom at which a feature fills most of the view
 *
 * A bounding box that crosses the date line (Russia, the United States)
 * is far wider than the feature and gives the lowest zoom, which is
 * right for a feature that covers much of a hemisphere.
 *
 * @param f - The country or state
 * @returns float64 - The zoom, within the limits for its kind
 */
func fitZoom(f geo.Feature) float64 {
	dLat := f.BBox[3] - f.BBox[1]
	dLon := (f.BBox[2] - f.BBox[0]) * math.Cos(f.Centroid[1]*math.Pi/180)

	span := math.Max(dLat, math.Abs(dLon))
	if span < 0.1 {
		span = 0.1
	}

	lo, hi := fitMinZoom, fitMaxZoom
	if f.Kind == "state" {
		lo, hi = fitMinStateZoom, fitMaxStateZoom
	}
	return math.Min(math.Max(fitK/span, lo), hi)
}
