// OLLIN — The Earth, in motion, in your terminal.
// Copyright (C) 2026 Cruz Cortes LLC
// SPDX-License-Identifier: AGPL-3.0-only
// Author: Gonzalo Cruz Cortes

// TIFF LZW
//
// Unpacks LZW as TIFF files use it: codes written most significant bit
// first, 9 bits wide to begin with and growing to 12, the width stepping
// up one code early (the "early change" every TIFF writer makes), with
// code 256 clearing the table and 257 ending the data. Go's compress/lzw
// reads the GIF and PDF forms and not this one.

package etopo

import "fmt"

// The codes with a meaning of their own, the first free code, and the
// size of the table (12 bits).
const (
	lzwClear, lzwEnd, lzwFirst = 256, 257, 258
	lzwMost                    = 4096
)

/**
 * unLZW - Unpacks TIFF LZW data
 *
 * @param src - The packed bytes
 * @param dst - Where to write; exactly len(dst) bytes are expected
 * @returns error - When the data is short, too long, or out of order
 */
func unLZW(src, dst []byte) error {
	var (
		prefix [lzwMost]uint16 // the code each code extends
		suffix [lzwMost]byte   // the byte it adds
		first  [lzwMost]byte   // the first byte of what it stands for
		length [lzwMost]int32  // how many bytes it stands for
	)
	for i := 0; i < 256; i++ {
		suffix[i], first[i], length[i] = byte(i), byte(i), 1
	}
	next, width, old := lzwFirst, uint(9), -1
	var bits uint32
	var have uint
	at, out := 0, 0

	for {
		for have < width {
			if at >= len(src) {
				if out == len(dst) {
					return nil
				}
				return fmt.Errorf("LZW data ends %d bytes short", len(dst)-out)
			}
			bits = bits<<8 | uint32(src[at])
			at++
			have += 8
		}
		code := int(bits >> (have - width) & (1<<width - 1))
		have -= width

		switch {
		case code == lzwEnd:
			if out != len(dst) {
				return fmt.Errorf("LZW data ends %d bytes short", len(dst)-out)
			}
			return nil
		case code == lzwClear:
			next, width, old = lzwFirst, 9, -1
			continue
		case code > next || code == next && old < 0:
			return fmt.Errorf("LZW code %d out of order", code)
		}

		// What the code stands for; a code not in the table yet is the
		// last one's bytes followed by their own first byte.
		n, from := int(length[code]), code
		if code == next {
			n, from = int(length[old])+1, old
		}
		if out+n > len(dst) {
			return fmt.Errorf("LZW data is longer than the tile")
		}
		end := out + n
		if code == next {
			end--
			dst[end] = first[old]
		}
		for c := from; end > out; c = int(prefix[c]) {
			end--
			dst[end] = suffix[c]
		}
		head := dst[out]
		out += n

		if old >= 0 && next < lzwMost {
			prefix[next], suffix[next] = uint16(old), head
			first[next], length[next] = first[old], length[old]+1
			next++
			if next+1 >= 1<<width && width < 12 {
				width++
			}
		}
		old = code
	}
}
