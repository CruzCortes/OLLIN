// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Screen Styles
//
// A cell's look (colours, bold, ...) is the escape sequence that produces
// it. Storing that string in every cell would make a frame megabytes and
// every comparison a string compare, so each distinct sequence is stored
// ONCE here and cells carry its small number. Two cells look the same
// exactly when their numbers are equal — which is what makes comparing two
// frames cell by cell cheap enough to do on every frame.
//
// Style 0 is always "the terminal's default look".
//
// The table only ever grows, and is safe to use from the goroutine that
// paints frames and the one that writes them at the same time.

package screen

import (
	"strings"
	"sync"
)

// Style identifies one look in a Styles table. Zero is the default look.
type Style uint16

// Styles is the table of looks shared by every frame of one program.
type Styles struct {
	mu    sync.RWMutex
	seqs  []string // escape sequence per style; seqs[0] == ""
	plain []bool   // true when the style changes nothing but the text colour
	index map[string]Style
}

// NewStyles creates a table holding only the default look.
func NewStyles() *Styles {
	return &Styles{seqs: []string{""}, plain: []bool{true}, index: map[string]Style{"": 0}}
}

/**
 * Intern - Returns the Style for an escape sequence, adding it if new
 *
 * A Style is a uint16, so the table holds 65536 looks at most. Once it is
 * full, a sequence it has not seen gets the default look instead.
 *
 * @param seq - One or more SGR sequences ("\x1b[38;2;255;216;107m"), applied
 *              on top of the default look. Empty means the default look.
 * @returns Style - Stable for the life of the table
 */
func (s *Styles) Intern(seq string) Style {
	s.mu.RLock()
	st, ok := s.index[seq]
	s.mu.RUnlock()
	if ok {
		return st
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if st, ok := s.index[seq]; ok {
		return st
	}
	if len(s.seqs) > 0xFFFF {
		return 0 // table full: fall back to the default look
	}
	st = Style(len(s.seqs))
	s.seqs = append(s.seqs, seq)
	s.plain = append(s.plain, foregroundOnly(seq))
	s.index[seq] = st
	return st
}

// Seq returns the escape sequence behind a style.
func (s *Styles) Seq(st Style) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if int(st) < len(s.seqs) {
		return s.seqs[st]
	}
	return ""
}

// Plain reports whether a style changes only the text colour. A blank cell
// in a plain style looks exactly like a blank cell in any other plain style.
func (s *Styles) Plain(st Style) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return int(st) < len(s.plain) && s.plain[st]
}

// table returns the current contents for a reader that will not hold the
// lock. Safe because entries are never changed once added.
func (s *Styles) table() (seqs []string, plain []bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.seqs, s.plain
}

/**
 * foregroundOnly - Reports whether a sequence changes only the text colour
 *
 * True for the empty sequence (the default look) and for a single SGR
 * sequence that sets the text colour and nothing else: "38;2;r;g;b",
 * "38;5;n", or "30".."37" / "90".."97". Moving between two such styles
 * needs no reset in between: the new colour simply replaces the old one.
 *
 * @param seq - Escape sequence as given to Intern
 * @returns bool - True when the sequence is empty or sets only the text colour
 */
func foregroundOnly(seq string) bool {
	if seq == "" {
		return true
	}
	if !strings.HasPrefix(seq, "\x1b[") || !strings.HasSuffix(seq, "m") {
		return false
	}
	body := seq[2 : len(seq)-1]
	if strings.ContainsAny(body, "\x1b[m") {
		return false // more than one sequence
	}
	parts := strings.Split(body, ";")
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, ch := range p {
			if ch < '0' || ch > '9' {
				return false
			}
		}
	}
	switch {
	case parts[0] == "38" && len(parts) == 5 && parts[1] == "2":
		return true
	case parts[0] == "38" && len(parts) == 3 && parts[1] == "5":
		return true
	case len(parts) == 1 && len(parts[0]) == 2 &&
		(parts[0][0] == '3' || parts[0][0] == '9') && parts[0][1] >= '0' && parts[0][1] <= '7':
		return true
	}
	return false
}
