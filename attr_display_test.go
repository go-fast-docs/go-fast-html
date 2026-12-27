// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// TestAttributeNoteDisplay: the note of an attribute's text carries the
// display reason the page declares for the element the attribute is on,
// the one a block of that element's content has, and none of its own:
// the title of a hidden element is not given as shown.
func TestAttributeNoteDisplay(t *testing.T) {
	for _, c := range []struct {
		format, src, attr, text string
		want                    gofastcore.Display
	}{
		{"html", `<p hidden title="Tip">x</p>`, "title", "Tip", gofastcore.DisplayHidden},
		{"html", `<p hidden="until-found" title="Tip">x</p>`, "title", "Tip", gofastcore.DisplayHidden},
		{"html", `<p style="display:none" title="Tip">x</p>`, "title", "Tip", gofastcore.DisplayHidden},
		{"html", `<div hidden><p>a <span aria-label="Label">x</span></p></div>`, "aria-label", "Label", gofastcore.DisplayHidden},
		{"html", `<p>a <span hidden title="Tip">x</span> b</p>`, "title", "Tip", gofastcore.DisplayHidden},
		{"html", `<div style="visibility:hidden"><input placeholder="Your name"></div>`, "placeholder", "Your name", gofastcore.DisplayHidden},
		{"html", `<div style="visibility:hidden"><p style="visibility:visible" title="Tip">x</p></div>`, "title", "Tip", 0},
		{"html", `<template><p title="Tip">x</p></template>`, "title", "Tip", gofastcore.DisplayHidden},
		{"html", `<p style="opacity:0" aria-description="Described">x</p>`, "aria-description", "Described", gofastcore.DisplayNoInk},
		{"html", `<p style="color:transparent" title="Tip">x</p>`, "title", "Tip", gofastcore.DisplayNoInk},
		{"html", `<svg display="none"><g aria-label="Label"><text>x</text></g></svg>`, "aria-label", "Label", gofastcore.DisplayHidden},
		{"html", `<img usemap="#m" src=k.png><map name=m hidden><area alt="Home" href="/"></map>`, "alt", "Home", gofastcore.DisplayHidden},
		{"html", `<img hidden alt="A kite" title="Seen in May" src=k.png>`, "title", "Seen in May", gofastcore.DisplayHidden},
		{"html", `<table><tr><td>x <span hidden title="Tip">z</span></td><td>y</td></tr></table>`, "title", "Tip", gofastcore.DisplayHidden},
		{"html", `<p title="Tip">x</p>`, "title", "Tip", 0},
		{"html", `<img usemap="#m" src=k.png><map name=m><area alt="Home" href="/"></map>`, "alt", "Home", 0},
		{"md", "a\n\n<div hidden>\n\n[x](/y \"Tip\")\n\n</div>\n", "title", "Tip", gofastcore.DisplayHidden},
		{"md", "a [x](/y \"Tip\")\n", "title", "Tip", 0},
	} {
		for _, mode := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesNone} {
			doc := extractAs(t, c.format, c.src, &gofastcore.Options{Images: mode, Spans: true})
			n := 0
			for _, b := range doc.Parts[0].Blocks {
				if b.Kind != gofastcore.KindNote || b.Attrs[gofastcore.AttrNoteType] != gofastcore.NoteAttribute || b.Attrs["attribute"] != c.attr || b.Text != c.text {
					continue
				}
				n++
				if b.Display != c.want {
					t.Errorf("%s (image mode %d): the %s note's display reason is %q, want %q", c.src, mode, c.attr, b.Display, c.want)
				}
			}
			if n != 1 {
				t.Errorf("%s (image mode %d): %d notes of %s %q: %s", c.src, mode, n, c.attr, c.text, show(doc))
			}
		}
	}
	// The note says of the element what the element's own block says.
	doc := extract(t, `<p hidden title="Tip">Text.</p><p title="Shown tip">More.</p>`, nil)
	if got, want := show(doc), `note{hidden}"Tip" paragraph{hidden}"Text." note"Shown tip" paragraph"More."`; got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	// An EPUB chapter: as a page.
	b := buildEPUB(t,
		"META-INF/container.xml", container,
		"OEBPS/content.opf", opf3,
		"OEBPS/nav.xhtml", nav,
		"OEBPS/text/ch1.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body><p hidden="hidden" title="Tip">One.</p></body></html>`,
		"OEBPS/text/ch 2.xhtml", `<html><body><p>Two.</p></body></html>`,
		"OEBPS/text/notes.xhtml", `<html><body><p>A note.</p></body></html>`,
	)
	epub := extractEPUB(t, b, nil)
	if got, want := show(epub), `note{hidden}"Tip" paragraph{hidden}"One."`; got != want {
		t.Errorf("EPUB: got %s\nwant %s", got, want)
	}
}
