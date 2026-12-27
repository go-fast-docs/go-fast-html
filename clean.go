// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
)

// The cleaning of text that does not go through core's blocktext: the
// fields of a CSV file, plain text, JSON and YAML, metadata. What is done
// to a character is core's rule (its documentation, Text conventions); what
// differs from clean.AppendCounts is that a form feed or a vertical tab
// is no line end here, and is dropped.

// isC1 reports whether a code point from U+0080 to U+009F is at b[i]: its
// UTF-8 is 0xC2 and the byte of its value.
func isC1[T ~string | ~[]byte](b T, i int) bool {
	return b[i] == 0xC2 && i+1 < len(b) && b[i+1] >= 0x80 && b[i+1] <= 0x9F
}

// appendC1 appends what the code point from U+0080 to U+009F whose value
// is c is read as: the windows-1252 character of that value, or U+FFFD
// for one of the five that have none (core's rule, clean.AppendCounts).
// It is counted in *n.
func appendC1(dst []byte, c byte, n *clean.Counts) []byte {
	dst, m := clean.AppendCounts(dst, []byte{0xC2, c}, clean.Verbatim)
	n.Add(m)
	return dst
}

// cleanAppend appends field text to dst following the text conventions:
// control characters other than tab and line feed are dropped, a code
// point from U+0080 to U+009F is read as the windows-1252 character of
// its value (appendC1), and ligatures are written as their letters.
// Nothing else is changed: white space is kept as written. src is valid
// UTF-8. What was done is counted in *n, but for carriage returns and
// form feeds, which are white space.
func cleanAppend(dst, src []byte, n *clean.Counts) []byte {
	from := 0
	for i := 0; i < len(src); {
		c := src[i]
		if c >= 0x20 && c < 0x7F {
			i++ // printable ASCII: kept
			continue
		}
		size := 0 // the length of what is dropped or rewritten at i
		var lig string
		switch {
		case c < 0x20 && c != '\t' && c != '\n', c == 0x7F:
			size = 1
			if c != '\r' && c != '\f' {
				n.Removed++
			}
		case isC1(src, i):
			size = 2
		case c == 0xEF && i+2 < len(src) && src[i+1] == 0xAC && src[i+2] <= 0x86:
			r, w := utf8.DecodeRune(src[i:])
			if lig = gofastcore.Ligature(r); lig != "" {
				size = w
			}
		}
		if size == 0 {
			i++
			continue
		}
		dst = append(dst, src[from:i]...)
		if c == 0xC2 {
			dst = appendC1(dst, src[i+1], n)
		}
		dst = append(dst, lig...)
		i += size
		from = i
	}
	return append(dst, src[from:]...)
}

// dropControls appends src to dst without its control characters other
// than tab, and with its code points from U+0080 to U+009F read as
// windows-1252 characters (appendC1): verbatim otherwise, as code is. src
// is valid UTF-8, a line without its end. What was done is counted in *n.
func dropControls(dst, src []byte, n *clean.Counts) []byte {
	from := 0
	for i := 0; i < len(src); {
		c := src[i]
		if c >= 0x20 && c != 0x7F && c != 0xC2 || c == '\t' {
			i++
			continue
		}
		c1 := isC1(src, i)
		if c == 0xC2 && !c1 {
			i++
			continue
		}
		dst = append(dst, src[from:i]...)
		if c1 {
			dst = appendC1(dst, src[i+1], n)
			i++
		} else {
			n.Removed++
		}
		i++
		from = i
	}
	if from == 0 && dst == nil {
		return src // nothing changed: the line as it is
	}
	return append(dst, src[from:]...)
}

// cleanWithin appends what f (cleanAppend, dropControls) makes of src to
// dst, no more than limit bytes of it, cut where a character starts: the
// bound is on the text given, which can be longer than what was read. It
// returns also how many bytes of src it read, up to the last character
// kept; only those are counted in *n.
func cleanWithin(dst, src []byte, limit int, f func(dst, src []byte, n *clean.Counts) []byte, n *clean.Counts) ([]byte, int) {
	var one []byte // what a character gives
	room, read := limit, 0
	for i := 0; i < len(src); {
		_, size := utf8.DecodeRune(src[i:])
		var m clean.Counts
		one = f(append(one[:0], 0), src[i:i+size], &m)[1:]
		i += size
		if len(one) > room {
			break
		}
		if len(one) == 0 {
			continue // counted with the next character kept
		}
		if read < i-size {
			f(append([]byte(nil), 0), src[read:i-size], n)
		}
		dst, room, read = append(dst, one...), room-len(one), i
		n.Add(m)
	}
	return dst, read
}
