// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Overlay Compositor: test setup
//
// Runs before every test in the package.

package overlay

import (
	"os"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

// TestMain turns colour on. Under "go test" there is no terminal, so
// lipgloss would otherwise render every colour as nothing and every cell
// would share one style — tests about colour would pass without testing
// anything.
func TestMain(m *testing.M) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	os.Exit(m.Run())
}
