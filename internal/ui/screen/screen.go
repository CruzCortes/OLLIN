// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Screen
//
// The one and only writer to the terminal.
//
// The program paints a Frame and hands it to Present. A dedicated goroutine
// compares it with what the terminal is showing and sends the difference
// (see encode.go). Two rules make this fast AND keep the keyboard
// responsive however slow the terminal is:
//
//   1. LATEST FRAME WINS. If a new frame arrives while the previous one is
//      still being written, it replaces any frame that was waiting. Frames
//      are never queued. Hold an arrow key down and the globe is drawn as
//      often as the terminal can take it — never more, and never later
//      than one frame behind what you did.
//
//   2. THE PROGRAM NEVER WAITS FOR THE TERMINAL. Present only swaps a
//      pointer. The slow part — the write — happens on the writer
//      goroutine, so a terminal that is busy cannot delay a key press.
//
// (Bubble Tea's own renderer cannot do this job: it compares whole lines,
// so a single light changing colour re-sends its entire row, and it does
// not use synchronized output. OLLIN therefore mutes Bubble Tea's output
// and keeps it for what it is good at — raw mode, input, the window size,
// timing — while this package owns what is on the screen. See cmd/ollin.)
//
// Because it is the only writer, the Screen also owns the terminal modes
// that a renderer normally manages: alternate screen, hidden cursor,
// bracketed paste. They are set together with the first frame — by then
// the program has put the terminal in raw mode — and Close puts everything
// back.

package screen

import (
	"io"
	"sync"
)

const (
	// Alternate screen, hide the cursor, bracketed paste (so pasted text
	// arrives as a paste, not as typed keys), default look, blank screen,
	// cursor to the top left.
	enterSeq = "\x1b[?1049h\x1b[?25l\x1b[?2004h\x1b[0m\x1b[2J\x1b[H"
	// Default look, then the three modes put back in the reverse order.
	leaveSeq = "\x1b[0m\x1b[?2004l\x1b[?25h\x1b[?1049l"

	// maxSpare bounds the pool of recycled frames.
	maxSpare = 4
)

// Screen presents frames on a terminal.
type Screen struct {
	out io.Writer

	mu      sync.Mutex
	pending *Frame   // newest frame not yet written; nil if none
	spare   []*Frame // frames ready to be reused
	redraw  bool     // next write must repaint from scratch
	closed  bool

	wake chan struct{} // "pending may be set"
	quit chan struct{}
	done chan struct{} // closed when the writer goroutine has exited

	// Owned by the writer goroutine (and read by Close once it has exited).
	shown   *Frame // what the terminal currently shows
	entered bool   // the terminal modes have been set
	buf     []byte
	enc     encoder
}

/**
 * Open - Starts presenting on a terminal
 *
 * Nothing is written until the first frame is presented.
 *
 * @param out - The terminal (os.Stdout)
 * @returns *Screen - Call Close when done, or the terminal stays in the
 *                    alternate screen with its cursor hidden
 * @example
 * scr := screen.Open(os.Stdout)
 * defer scr.Close()
 */
func Open(out io.Writer) *Screen {
	s := &Screen{
		out:  out,
		wake: make(chan struct{}, 1),
		quit: make(chan struct{}),
		done: make(chan struct{}),
	}
	go s.run()
	return s
}

/**
 * Frame - A blank frame to paint, recycled from earlier frames when possible
 * @param styles - Style table the frame's cells will refer to
 * @param w, h - Size in cells
 * @returns *Frame - The caller's to paint, until it is given to Present
 */
func (s *Screen) Frame(styles *Styles, w, h int) *Frame {
	s.mu.Lock()
	var f *Frame
	if n := len(s.spare); n > 0 {
		f = s.spare[n-1]
		s.spare = s.spare[:n-1]
	}
	s.mu.Unlock()

	if f == nil {
		return NewFrame(styles, w, h)
	}
	f.Styles = styles
	f.Reset(w, h)
	return f
}

/**
 * Present - Shows a frame as soon as the terminal is free
 *
 * Returns immediately. The frame now belongs to the Screen: do not touch
 * it again. If an earlier frame is still waiting, it is dropped in favour
 * of this one. After Close the frame is dropped and nothing is written.
 *
 * @param f - The frame to show
 */
func (s *Screen) Present(f *Frame) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if s.pending != nil {
		s.recycle(s.pending)
	}
	s.pending = f
	s.mu.Unlock()

	select {
	case s.wake <- struct{}{}:
	default: // the writer already knows there is work
	}
}

// Invalidate makes the next frame presented repaint the whole screen, for
// when the terminal's contents can no longer be trusted (resized, cleared).
func (s *Screen) Invalidate() {
	s.mu.Lock()
	s.redraw = true
	s.mu.Unlock()
}

// recycle returns a frame to the pool. Caller holds s.mu.
func (s *Screen) recycle(f *Frame) {
	if len(s.spare) < maxSpare {
		s.spare = append(s.spare, f)
	}
}

// run is the writer goroutine: the only place that writes frames.
func (s *Screen) run() {
	defer close(s.done)
	for {
		select {
		case <-s.quit:
			return
		case <-s.wake:
		}

		s.mu.Lock()
		f := s.pending
		s.pending = nil
		// A wake with no frame must not use up a pending Invalidate.
		redraw := false
		if f != nil {
			redraw, s.redraw = s.redraw, false
		}
		s.mu.Unlock()
		if f == nil {
			continue
		}

		s.buf = s.buf[:0]
		if !s.entered {
			s.buf = append(s.buf, enterSeq...)
			s.entered = true
		}
		s.buf = s.enc.encode(s.buf, s.shown, f, redraw)
		if len(s.buf) > 0 {
			// One write per frame. This is the only call that can block on
			// a slow terminal, and nothing else waits on this goroutine.
			s.out.Write(s.buf)
		}

		s.mu.Lock()
		if s.shown != nil {
			s.recycle(s.shown)
		}
		s.mu.Unlock()
		s.shown = f
	}
}

/**
 * Close - Stops presenting and gives the terminal back as it was found
 *
 * Waits for a frame that is mid-write to finish, so the restore sequence
 * can never be interleaved with a frame. A frame still waiting is dropped.
 * A Screen that never wrote a frame writes nothing here either. Safe to
 * call more than once.
 */
func (s *Screen) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.pending = nil
	s.mu.Unlock()

	close(s.quit)
	<-s.done
	if s.entered {
		io.WriteString(s.out, leaveSeq)
	}
}
