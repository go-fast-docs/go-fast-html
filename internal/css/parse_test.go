// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package css

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/clean"
)

// slowParse is Parse as it is easiest to read: the declarations split
// first, each property kept by its name.
func slowParse(s string) Style {
	if len(s) > MaxLen {
		s = s[:MaxLen]
	}
	var st Style
	important := map[string]bool{}
	for _, decl := range slowSplit(stripComments(s)) {
		prop, val, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		prop = strings.ToLower(clean.TrimSpace(prop))
		val = clean.TrimSpace(val)
		imp := false
		if i := strings.LastIndexByte(val, '!'); i >= 0 && strings.EqualFold(clean.TrimSpace(val[i+1:]), "important") {
			val, imp = clean.TrimSpace(val[:i]), true
		}
		lv := strings.ToLower(val)
		if prop == "image-orientation" && !slices.Contains(orientations, lv) {
			continue
		}
		if important[prop] && !imp {
			continue
		}
		important[prop] = important[prop] || imp
		switch prop {
		case "display":
			st.Display = lv
		case "visibility":
			st.Visibility = lv
		case "opacity":
			if v, ok := number(lv); ok {
				st.Opacity, st.OpacitySet = math.Max(0, math.Min(1, v)), true
			}
		case "color":
			if a, ok := Alpha(lv); ok {
				st.ColorAlpha, st.ColorSet = a, true
			} else if lv == "inherit" || lv == "unset" || lv == "currentcolor" {
				st.ColorSet = false
			}
		case "white-space":
			st.WhiteSpace = lv
		case "image-orientation":
			st.ImageOrientation = lv
		}
	}
	return st
}

func slowSplit(s string) []string {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0 && c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth = max(depth-1, 0)
		case c == ';' && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// TestParseAgainstSlow: Parse gives what slowParse gives, for styles put
// together from pieces that matter to it.
func TestParseAgainstSlow(t *testing.T) {
	pieces := []string{"display", "DISPLAY", "visibility", "opacity", "color", "Color", "white-space", "image-orientation",
		"margin", "width", "opaque", ":", ":", ":", ";", ";", ";", " ", "\t", "\u0085", "!important", "! IMPORTANT", "!", "none", "Hidden",
		"visible", "0", "50%", "transparent", "rgba(0,0,0,0)", "#fff0", "inherit", "pre-wrap", "from-image", "90deg", "(", ")", "'", `"`, `\`,
		"/*", "*/", "url(a;b)", "\u212a", "é", "\xff", "display:none", "color:red;"}
	r := rand.New(rand.NewPCG(1, 2))
	for range 200_000 {
		var b strings.Builder
		for range r.IntN(14) {
			b.WriteString(pieces[r.IntN(len(pieces))])
		}
		if got, want := Parse(b.String()), slowParse(b.String()); got != want {
			t.Fatalf("%q: got %+v, want %+v", b.String(), got, want)
		}
	}
}

// TestParseAllocates nothing for the styles pages have.
func TestParseAllocates(t *testing.T) {
	const s = "margin: 0; font-family: 'Open Sans', sans-serif; color: rgb(10, 20, 30); display: block !important; width: 100%"
	if n := testing.AllocsPerRun(100, func() { Parse(s) }); n > 1 { // the parts of the colour
		t.Errorf("%v allocations", n)
	}
}
