// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"strings"
	"testing"

	gofastcore "github.com/go-fast-docs/go-fast-core"
)

// TestAdjacentLinks: links that only their style sets apart do not run
// together, and a word in two pieces stays one.
func TestAdjacentLinks(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{`<p><a href="?p=52">52</a><a href="?p=53">53</a><a href="?p=54">54</a></p>`, "52 53 54"},
		{`<p><a href="/a">One</a> <a href="/b">Two</a></p>`, "One Two"},
		{`<p><a href="/a">wo</a><a href="/a">rd</a></p>`, "word"},
		{`<p><span><span>starting at </span><span>$27,879</span></span><a href="/c">2026 Corolla</a></p>`, "starting at $27,879 2026 Corolla"},
		{`<p><b>pre</b><a href="/c">fix</a></p>`, "prefix"},
		{`<p>10<a href="/c">20</a></p>`, "1020"},
		{`<table><tr><td><a href="/1">1</a><a href="/2">2</a></td><td>x</td></tr></table>`, "1 2|x"},
		// A link with no text, or that begins with the punctuation that ends
		// what is before it, is not set apart from it.
		{`<p>Daya<a href="#n1"><sup>1,</sup></a><a href="https://orcid.org/1"><img src="s.jpg" alt="symbol"></a>, Leathwhite</p>`, "Daya1,, Leathwhite\nsymbol"},
		{`<p><a href="/n">Naiktari</a><a href="#c"><sup>,</sup></a>Pratima</p>`, "Naiktari,Pratima"},
		{`<p><a href="/n">rodo.html</a><a href="/m"> . </a></p>`, "rodo.html ."},
		{`<p><a href="/n">rodo.html</a><a href="/m"><b></b><b>.</b></a></p>`, "rodo.html."},
		{`<p><a href="/1">1</a><a href="/i"><img src="s.jpg"></a><a href="/2">2</a></p>`, "1 2\n"},
		{`<p><a href="/9">9</a><a href="/m">...</a><a href="/20">20</a></p>`, "9 ... 20"},
		{`<p><a href="/j">Java</a><a href="/n">.NET</a><a href="/p">(PHP)</a></p>`, "Java .NET (PHP)"},
	} {
		for _, spans := range []bool{false, true} {
			doc := extract(t, c.src, &gofastcore.Options{Spans: spans})
			if got := cellsAndText(doc); got != c.want {
				t.Errorf("%s (spans %v): %q, want %q", c.src, spans, got, c.want)
			}
		}
	}
}

// TestOrderedListInACell: a cell is one text, and the numbers of an
// ordered list in it are written there.
func TestOrderedListInACell(t *testing.T) {
	src := `<table><tr><td>Why:<ol start="22"><li>Not logged in.<li>No right.</ol></td><td><ul><li>one<li>two</ul></td></tr></table>`
	if got, want := cellsAndText(extract(t, src, nil)), "Why:\n22. Not logged in.\n23. No right.|one\ntwo"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func cellsAndText(doc *gofastcore.Document) string {
	var out []string
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Table == nil {
				out = append(out, b.Text)
				continue
			}
			for _, r := range b.Table.Rows {
				out = append(out, strings.Join(r, "|"))
			}
		}
	}
	return strings.Join(out, "\n")
}
