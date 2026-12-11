// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// Airport File Format
//
// How the airport list is written to and read from
// res/data/aviation/airports.bin. cmd/airportbuild calls Encode; the app
// calls Load. Both ends of the format are here so they cannot drift apart.
//
// File format (little-endian):
//   "GAP1"            4-byte magic
//   gzip of:
//     uint32 count
//     per airport:
//       3 bytes  IATA code
//       4 bytes  ICAO code, padded with spaces (all spaces = none)
//       uint8    size                see Size
//       int32    latitude, int32 longitude, in 0.0001 degrees
//       int16    height above the sea, metres
//       2 bytes  country (ISO 3166 two-letter code)
//       uint8    city length, then the city (UTF-8)
//       uint8    name length, then the name (UTF-8)

package aviation

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"unicode/utf8"
)

const (
	magic = "GAP1"

	// degreeUnits is how many file units make a degree (about 11 m each).
	degreeUnits = 10000.0

	// maxText is the longest city or name the file holds, in bytes.
	maxText = 255

	// maxAirports guards Load against a corrupt count.
	maxAirports = 100000
)

/**
 * Encode - Writes a set in the airport file format
 *
 * A city or name longer than maxText bytes is cut short, and a height
 * beyond what an int16 holds is held to its limit.
 *
 * @param w - Where to write
 * @param s - The airports
 * @returns error - A write error, if any
 */
func Encode(w io.Writer, s *Set) error {
	var raw bytes.Buffer
	_ = binary.Write(&raw, binary.LittleEndian, uint32(len(s.all)))
	for i := range s.all {
		a := &s.all[i]
		raw.WriteString(fixed(a.IATA, 3))
		raw.WriteString(fixed(a.ICAO, 4))
		raw.WriteByte(uint8(a.Size))
		_ = binary.Write(&raw, binary.LittleEndian, int32(math.Round(a.Lat*degreeUnits)))
		_ = binary.Write(&raw, binary.LittleEndian, int32(math.Round(a.Lon*degreeUnits)))
		_ = binary.Write(&raw, binary.LittleEndian, int16(min(max(a.Metres, math.MinInt16), math.MaxInt16)))
		raw.WriteString(fixed(a.Country, 2))
		for _, text := range [2]string{a.City, a.Name} {
			text = clip(text, maxText)
			raw.WriteByte(uint8(len(text)))
			raw.WriteString(text)
		}
	}

	if _, err := io.WriteString(w, magic); err != nil {
		return err
	}
	zw, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	if _, err := zw.Write(raw.Bytes()); err != nil {
		return err
	}
	return zw.Close()
}

/**
 * Load - Decodes the embedded airport list
 *
 * The file is refused when it is cut short, counts more than maxAirports,
 * or holds an unknown size or a place off the Earth. What it holds is
 * then passed through FromAirports, which sorts and cleans it.
 *
 * @param data - Contents of res/data/aviation/airports.bin
 * @returns *Set - The airports; nil for a file that cannot be read
 * @returns error - What is wrong with the file, if anything
 */
func Load(data []byte) (*Set, error) {
	if len(data) < len(magic) || string(data[:len(magic)]) != magic {
		return nil, errors.New("aviation: not an airport list")
	}
	zr, err := gzip.NewReader(bytes.NewReader(data[len(magic):]))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}

	r := reader{buf: raw}
	n := int(r.u32())
	if r.bad || n > maxAirports {
		return nil, errCorrupt
	}
	list := make([]Airport, 0, n)
	for i := 0; i < n; i++ {
		a := Airport{IATA: trimPad(r.text(3)), ICAO: trimPad(r.text(4)), Size: Size(r.u8())}
		a.Lat = float64(int32(r.u32())) / degreeUnits
		a.Lon = float64(int32(r.u32())) / degreeUnits
		a.Metres = int(int16(r.u16()))
		a.Country = trimPad(r.text(2))
		a.City = r.text(int(r.u8()))
		a.Name = r.text(int(r.u8()))
		if r.bad || a.Size >= sizes || math.Abs(a.Lat) > 90 || math.Abs(a.Lon) > 180 {
			return nil, errCorrupt
		}
		list = append(list, a)
	}
	return FromAirports(list), nil
}

// errCorrupt is what Load says of a file that is cut short or makes no sense.
var errCorrupt = errors.New("aviation: the airport list is corrupt")

// reader takes fields off the front of a buffer; once it runs short it
// is bad and everything after reads as zero.
type reader struct {
	buf []byte
	bad bool
}

// take is the next n bytes; n zero bytes once the buffer has run short.
func (r *reader) take(n int) []byte {
	if r.bad || n < 0 || n > len(r.buf) {
		r.bad = true
		return make([]byte, max(n, 0))
	}
	out := r.buf[:n]
	r.buf = r.buf[n:]
	return out
}

// The fields of the format, each taken off the front (little-endian).
func (r *reader) u8() uint8         { return r.take(1)[0] }
func (r *reader) u16() uint16       { return binary.LittleEndian.Uint16(r.take(2)) }
func (r *reader) u32() uint32       { return binary.LittleEndian.Uint32(r.take(4)) }
func (r *reader) text(n int) string { return string(r.take(n)) }

// fixed makes a code exactly n bytes: cut short or padded with spaces.
func fixed(s string, n int) string {
	for len(s) < n {
		s += " "
	}
	return s[:n]
}

// trimPad takes the padding spaces off the end of a code.
func trimPad(s string) string {
	for len(s) > 0 && s[len(s)-1] == ' ' {
		s = s[:len(s)-1]
	}
	return s
}

// clip shortens text to at most n bytes without splitting a character.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
