// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package warn counts what cleaning did to the text given of a value that
// a bound cut, by this library's cleaning. What the libraries share in
// saying what a document lost is go-fast-core's package loss.
package warn

import (
	"sort"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/clean"
)

// Given returns the counts of the text given of a value that a bound cut:
// raw is the value as read, all what cleaning counted over the whole of
// it, kept the bytes of the cleaned text given, its first, and f the
// cleaning. Text that is given nowhere raises no count, and neither does
// what is removed after the last character kept. It is to this library's
// cleaning, which collapses white space too, what loss.CleanBounded
// is to core's alone.
func Given(raw string, all clean.Counts, kept int, f func(string) (string, clean.Counts)) clean.Counts {
	if all == (clean.Counts{}) || kept <= 0 {
		return clean.Counts{}
	}
	// The least of raw that gives the text kept: what it gives grows with
	// it. A value past its bound is rare, and this is done only for one
	// that cleaning changed.
	start := func(i int) int {
		for i < len(raw) && !utf8.RuneStart(raw[i]) {
			i++
		}
		return i
	}
	i := sort.Search(len(raw), func(i int) bool {
		s, _ := f(raw[:start(i)])
		return len(s) >= kept
	})
	_, n := f(raw[:start(i)])
	return n
}
