// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package css reads the declarations of an inline style attribute that
// say how content is displayed: display, visibility, opacity, the alpha of
// the text colour, white-space and image-orientation. Nothing is measured
// or compared: colours are read only for whether they are fully
// transparent. Stylesheets are not read.
package css

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/go-fast-docs/go-fast-core/clean"
)

// Style holds what an inline style declares. A field is its zero value
// when the property is not declared.
type Style struct {
	Display    string // lowercased keyword
	Visibility string
	// Opacity, clamped to 0..1 as CSS clamps it.
	Opacity    float64
	OpacitySet bool
	// ColorAlpha is the alpha of the declared text colour, 0 for
	// transparent. ColorSet is false when no colour is declared, or the
	// value inherits (inherit, unset, currentcolor) or is not a colour.
	ColorAlpha float64
	ColorSet   bool
	WhiteSpace string
	// ImageOrientation is none for a picture shown as it is stored,
	// whatever its EXIF data says, else one of orientations.
	ImageOrientation string
}

// orientations are the values of image-orientation that browsers know. They
// pass over any other, as the angles that a draft of it had.
var orientations = []string{"none", "from-image", "initial", "inherit", "unset", "revert", "revert-layer", "revert-rule"}

// MaxLen bounds the length of a style attribute that is read; the rest is
// ignored.
const MaxLen = 16 << 10

// Parse reads an inline style. A declaration marked !important wins over
// a later one that is not; otherwise the last one wins.
func Parse(s string) Style {
	if len(s) > MaxLen {
		s = s[:MaxLen]
	}
	s = stripComments(s)
	var st Style
	var important property // those declared !important
	for more := true; more; {
		var decl string
		decl, s, more = nextDecl(s)
		prop, val, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		p := propertyOf(clean.TrimSpace(prop))
		if p == 0 {
			continue
		}
		val = clean.TrimSpace(val)
		imp := false
		if i := strings.LastIndexByte(val, '!'); i >= 0 && strings.EqualFold(clean.TrimSpace(val[i+1:]), "important") {
			val, imp = clean.TrimSpace(val[:i]), true
		}
		lv := strings.ToLower(val)
		if p == imageOrientation && !slices.Contains(orientations, lv) {
			continue // as browsers do, an earlier one stands
		}
		if important&p != 0 && !imp {
			continue
		}
		if imp {
			important |= p
		}
		switch p {
		case display:
			st.Display = lv
		case visibility:
			st.Visibility = lv
		case opacity:
			if v, ok := number(lv); ok {
				st.Opacity, st.OpacitySet = math.Max(0, math.Min(1, v)), true
			}
		case color:
			if a, ok := Alpha(lv); ok {
				st.ColorAlpha, st.ColorSet = a, true
			} else if lv == "inherit" || lv == "unset" || lv == "currentcolor" {
				st.ColorSet = false
			}
		case whiteSpace:
			st.WhiteSpace = lv
		case imageOrientation:
			st.ImageOrientation = lv
		}
	}
	return st
}

// property is one of the properties read, a bit each.
type property uint8

const (
	display property = 1 << iota
	visibility
	opacity
	color
	whiteSpace
	imageOrientation
)

// propertyOf returns the property named name, in any case; 0 for one that
// is not read.
func propertyOf(name string) property {
	switch len(name) {
	case len("color"), len("display"), len("visibility"), len("white-space"), len("image-orientation"):
	default:
		return 0 // as most are
	}
	switch strings.ToLower(name) {
	case "display":
		return display
	case "visibility":
		return visibility
	case "opacity":
		return opacity
	case "color":
		return color
	case "white-space":
		return whiteSpace
	case "image-orientation":
		return imageOrientation
	}
	return 0
}

func stripComments(s string) string {
	if !strings.Contains(s, "/*") {
		return s
	}
	var b strings.Builder
	for {
		i := strings.Index(s, "/*")
		if i < 0 {
			b.WriteString(s)
			return b.String()
		}
		b.WriteString(s[:i])
		b.WriteByte(' ')
		j := strings.Index(s[i+2:], "*/")
		if j < 0 {
			return b.String()
		}
		s = s[i+2+j+2:]
	}
}

// nextDecl returns the first declaration of s, up to a semicolon outside
// parentheses and quotes, what follows it, and whether there was such a
// semicolon.
func nextDecl(s string) (decl, rest string, more bool) {
	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			if depth > 0 {
				depth--
			}
		case c == ';' && depth == 0:
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

// number reads a number or a percentage, as a fraction.
func number(s string) (float64, bool) {
	pct := strings.HasSuffix(s, "%")
	v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if pct {
		v /= 100
	}
	return v, true
}
