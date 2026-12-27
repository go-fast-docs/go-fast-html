// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package dom

import "testing"

// TestClasses: the class of each name says which sets it is in, whatever
// was asked for before it.
func TestClasses(t *testing.T) {
	sets := map[class]map[string]bool{
		isPushesMarker: pushesMarker, isHeading: headings, isClosesP: closesP, isFormatting: formatting,
		isBlockEnd: blockEnd, isTablePart: tableParts, isVoid: void, isHeadContent: headContent,
		isSpecialName: special, isBreakout: breakoutTags, isTableOnly: tableOnly,
	}
	names := map[string]bool{"": true, "a": true, "x-card": true, "select": true, "ruby": true}
	for _, s := range sets {
		for n := range s {
			names[n] = true
		}
	}
	b := &builder{}
	for range 3 { // a map gives its names in another order each time
		for n := range names {
			c := b.classOf(n)
			for bit, s := range sets {
				if (c&bit != 0) != s[n] {
					t.Errorf("%q: class %b, in the set of %b: %v", n, c, bit, s[n])
				}
			}
			if b.classOf(n) != c {
				t.Errorf("%q: another class the second time", n)
			}
		}
	}
}
