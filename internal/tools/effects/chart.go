// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Chart Effect
//
// The side-effect emitted by /chart (internal/tools/systemtools): asks the
// caller to show a chart in the talk area above the input. The chart has
// been read and checked by then (internal/chart); the caller only shows it.

package effects

import "github.com/CruzCortes/OLLIN/internal/chart"

// ChartEffect asks the caller to show a chart in the talk area.
type ChartEffect struct {
	Spec chart.Spec
}

func (ChartEffect) isEffect() {}
