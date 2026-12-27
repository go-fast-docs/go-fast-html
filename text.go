// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"bytes"
	"context"
	"unicode"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/loss"
)

// plainText splits decoded plain text into paragraphs at blank lines and
// form feeds. Line breaks inside a paragraph are kept as hard breaks
// ("\n"): a text file does not say whether its lines are wrapped prose or
// lines that mean something (an address, a verse, a list), and keeping
// them loses nothing. Trailing white space of each line and control
// characters other than tab are dropped, code points from U+0080 to
// U+009F read as windows-1252 characters, and ligatures written as their
// letters. It reports whether the text budget cut the part off.
func plainText(ctx context.Context, src []byte, source func(int) int64, budget *gofastcore.TextBudget, part *gofastcore.Part) bool {
	var buf []byte
	start, end := -1, 0
	// What cleaning did: to the paragraph being read, and to those output
	// and blank lines read; a paragraph the budget leaves out is not
	// given, and its are not counted.
	var pending, cleaned clean.Counts
	defer func() { loss.Cleaned(part.Warn, cleaned, "") }()
	flush := func() bool {
		text := clean.TrimSpaceBytes(buf)
		buf = buf[:0]
		if len(text) == 0 {
			start = -1
			cleaned.Add(pending)
			pending = clean.Counts{}
			return true
		}
		if !budget.Take(gofastcore.BlockCost + len(text)) {
			return false
		}
		cleaned.Add(pending)
		pending = clean.Counts{}
		off := source(start)
		part.Blocks = append(part.Blocks, gofastcore.Block{Kind: gofastcore.KindParagraph, Text: string(text),
			Loc: gofastcore.Location{Offset: off, Length: source(end) - off}})
		start = -1
		return true
	}
	for pos, n := 0, 0; pos < len(src); n++ {
		if n&1023 == 0 && ctx.Err() != nil {
			return false
		}
		// One line, without its ending.
		e := pos
		for e < len(src) && src[e] != '\n' && src[e] != '\r' && src[e] != '\f' {
			e++
		}
		line := src[pos:e]
		next := e
		ff := false
		if e < len(src) {
			ff = src[e] == '\f'
			next++
			if src[e] == '\r' && next < len(src) && src[next] == '\n' {
				next++
			}
		}
		if blankLine(line) {
			if !flush() {
				return true
			}
			appendLine(nil, line, &cleaned)
		} else {
			if start < 0 {
				start = pos
			} else {
				buf = append(buf, '\n')
			}
			buf = appendLine(buf, line, &pending)
			end = e
		}
		if ff && !flush() {
			return true
		}
		pos = next
	}
	return !flush()
}

// blankLine reports whether b holds nothing but white space and control
// characters. U+0085 is neither: it is read as the ellipsis, as every
// code point from U+0080 to U+009F is read as a character.
func blankLine(b []byte) bool {
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		if !clean.IsSpace(r) && r >= 0x20 && r != 0x7F {
			return false
		}
		b = b[n:]
	}
	return true
}

// appendLine appends a line without its trailing white space, dropping
// control characters but tab, reading code points from U+0080 to U+009F
// as windows-1252 characters (appendC1) and writing ligatures as letters.
// It counts in *n what it drops and reads so.
func appendLine(dst, line []byte, n *clean.Counts) []byte {
	from := len(dst)
	for len(line) > 0 {
		r, size := utf8.DecodeRune(line)
		switch {
		case r < 0x20 && r != '\t' || r == 0x7F:
			n.Removed++
		case r >= 0x80 && r <= 0x9F:
			dst = appendC1(dst, byte(r), n)
		default:
			if l := gofastcore.Ligature(r); l != "" {
				dst = append(dst, l...)
			} else {
				dst = append(dst, line[:size]...)
			}
		}
		line = line[size:]
	}
	return dst[:from+len(bytes.TrimRightFunc(dst[from:], unicode.IsSpace))]
}
