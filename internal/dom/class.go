// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package dom

// class says which of the sets of elements the tree construction asks
// about (closesP, void, ...) an element's name is in, a bit each: a name is
// looked up once for its tag, not once for each set.
type class uint16

const (
	isPushesMarker class = 1 << iota
	isHeading
	isClosesP
	isFormatting
	isBlockEnd
	isTablePart
	isVoid
	isHeadContent
	isSpecialName
	isBreakout
	// isTableOnly: text and most elements do not belong directly in the
	// element, and are put before the table.
	isTableOnly
)

// classes has the class of each name that is in one of the sets.
var classes = func() map[string]class {
	m := map[string]class{}
	for _, s := range []struct {
		names map[string]bool
		bit   class
	}{
		{pushesMarker, isPushesMarker}, {headings, isHeading}, {closesP, isClosesP}, {formatting, isFormatting},
		{blockEnd, isBlockEnd}, {tableParts, isTablePart}, {void, isVoid}, {headContent, isHeadContent},
		{special, isSpecialName}, {breakoutTags, isBreakout}, {tableOnly, isTableOnly},
	} {
		for name := range s.names {
			m[name] |= s.bit
		}
	}
	return m
}()

// classOf returns the class of the element name. The last one asked for is
// kept: the name of a tag is asked for again where its element is made.
func (b *builder) classOf(name string) class {
	if name != b.lastName {
		b.lastName, b.lastClass = name, classes[name]
	}
	return b.lastClass
}
