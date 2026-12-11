// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Scene: benchmarks
//
// What a frame costs to paint and to send.

package scene

import (
	"testing"

	"github.com/CruzCortes/OLLIN/internal/ui/screen"
)

// The two kinds of frame OLLIN draws, at their worst: a large terminal
// (240x65) zoomed in on Germany on a winter night, about three thousand
// lights on screen.
//
//   go test -bench . -benchmem ./internal/ui/scene/
//
// "bytes/frame" is what the terminal has to parse for the frame — the
// number that decides whether the picture tears.

// BenchmarkAnimationFrame is a frame while you are looking: the view holds
// still and the lights twinkle.
func BenchmarkAnimationFrame(b *testing.B) {
	p := newPainter(b)
	cfg := aim(240, 65, 51, 10, 20)
	prev := paint(p, cfg, 1, night, 0)
	next := screen.NewFrame(p.styles, cfg.Width, cfg.Height)

	sent := 0
	b.ResetTimer()
	for i := 1; i <= b.N; i++ {
		next.Reset(cfg.Width, cfg.Height)
		p.Paint(next, cfg, 1, night, float64(i)*0.1, nil)
		sent += len(screen.Diff(prev, next))
		prev, next = next, prev
	}
	b.ReportMetric(float64(sent)/float64(b.N), "bytes/frame")
}

// BenchmarkSteeringFrame is a frame while you are steering: every frame is
// a new view, so the picture is worked out again and most of the screen
// changes.
func BenchmarkSteeringFrame(b *testing.B) {
	p := newPainter(b)
	cfg := aim(240, 65, 51, 10, 20)
	prev := paint(p, cfg, 1, night, 0)
	next := screen.NewFrame(p.styles, cfg.Width, cfg.Height)

	sent := 0
	b.ResetTimer()
	for i := 1; i <= b.N; i++ {
		cfg.RotationY += 0.10 / 20 // one press of an arrow key at this zoom
		next.Reset(cfg.Width, cfg.Height)
		p.Paint(next, cfg, 1, night, float64(i)*0.03, nil)
		sent += len(screen.Diff(prev, next))
		prev, next = next, prev
	}
	b.ReportMetric(float64(sent)/float64(b.N), "bytes/frame")
}
