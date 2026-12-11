// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Data Effect
//
// What /data asks of the app: show a set over the globe, or take away
// the one that is showing.

package effects

import (
	"time"

	"github.com/CruzCortes/OLLIN/internal/world/dataset"
)

// DataEffect asks the caller to show a data set over the globe, in place
// of any that is showing. A nil Set takes the layer away.
type DataEffect struct {
	Set  *dataset.Set
	Beat time.Duration // how long each time step stays up
	Once bool          // play through once and stop on the last step
	Pace string        // the speed's name, for reports ("fast")
}

func (DataEffect) isEffect() {}
