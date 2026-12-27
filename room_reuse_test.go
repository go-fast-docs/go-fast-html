// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// TestRoomOfTheLastPage: the room a page was read in is used again for the
// next one, and leaves nothing of the page in it: every page is read the
// same after any other, whatever that one left open or reached.
func TestRoomOfTheLastPage(t *testing.T) {
	pages := map[string]string{
		"empty":      "",
		"text":       "plain &amp; simple",
		"open":       `<div><b><i><a href="/x">never closed <p>`,
		"styles":     `<b style="display:none">a<p>b</b>c<p>d` + `<i style="color:transparent;` + strings.Repeat("margin:0;", 60) + `">e<p>f`,
		"long style": `<p style="` + strings.Repeat("margin:0;", 3000) + `">x`,
		"deep":       strings.Repeat("<div>", 700) + "deep",
		"stack":      strings.Repeat("<b><span>", 2500) + "wide",
		"formatting": strings.Repeat(`<b>`, 3) + strings.Repeat(`<i id=x><u class=y><em title=z>`, 30) + "<p>x",
		"table":      `<table><tr><td>1<td><a href="/2">2</a><tr><td><ul><li>3</table>after`,
		"anchors":    `<p id=a>x<span id=b></span><span id=c></span>`,
		"many":       strings.Repeat("<p>one of many</p>", 200),
		"sixty-four": strings.Repeat("<p>q</p>", 64),
		"footnotes":  `<p>x<a role="doc-noteref" href="#n">1</a><p>y<aside id="n" role="doc-footnote">note</aside>`,
		"controls":   "<p>a\x01b\u0085c<pre>  keep\n  this  </pre>",
		"frame":      `<iframe srcdoc="<p style='display:none'>in</p>"></iframe>out`,
		"script":     `<script>f()</script><svg><text>s</text><title>t`,
		"image":      `<img src="a.png" alt="b" title="c"><table><td>x</td></table>`,
		"attributes": "<p " + manyAttrs(600) + ">x</p><p " + manyAttrs(40) + ">y",
	}
	read := func(name string, spans bool) string {
		page := pages[name]
		d, err := (&Extractor{Format: "html"}).Extract(context.Background(), bytes.NewReader([]byte(page)), int64(len(page)), &gofastcore.Options{Spans: spans})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		j, err := json.Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		return string(j)
	}
	for _, spans := range []bool{false, true} {
		first := map[string]string{}
		for name := range pages {
			first[name] = read(name, spans)
		}
		for before := range pages {
			for name := range pages {
				read(before, spans)
				if got := read(name, spans); got != first[name] {
					t.Errorf("%s after %s, spans %v:\n%.400s\nand first\n%.400s", name, before, spans, got, first[name])
				}
			}
		}
	}
}

func manyAttrs(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "data-%d=%d ", i, i)
	}
	return b.String()
}
