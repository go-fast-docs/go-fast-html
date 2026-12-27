// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"context"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

const utf8BOM = "\xEF\xBB\xBF"

// charsetWarnings is the html.charset_unsupported messages of the
// document and its parts.
func charsetWarnings(doc *gofastcore.Document) string {
	var ms []string
	for _, w := range doc.AllWarnings() {
		if w.Code == WarnCharsetUnsupported {
			ms = append(ms, w.Message)
		}
	}
	return strings.Join(ms, " | ")
}

// A label that names no encoding decoded here decides nothing, as in
// go-fast-xml: text that is valid UTF-8 is read as UTF-8 (it was read as
// windows-1252, every letter outside ASCII wrong), any other as
// windows-1252, and the warning says which in go-fast-xml's words. After
// a byte order mark the page is read as the mark says, and the label is
// reported all the same (it was not said).
func TestUnknownCharsetLabel(t *testing.T) {
	const text = "café déjà vu, naïve"
	meta := `<meta charset="utf-8-w/o-bom"><p>` + text + `</p>`
	xdecl := `<?xml version="1.0" encoding="UTF8-BOM"?><html xmlns="http://www.w3.org/1999/xhtml"><body><p>` + text + `</p></body></html>`
	declares := func(label, as string) string {
		return `the document declares the encoding "` + label + `", which is not decoded; it was read as ` + as
	}
	for _, c := range []struct {
		name, format, src, want string
	}{
		{"meta, valid UTF-8", "html", meta, declares("utf-8-w/o-bom", "UTF-8")},
		{"meta, ASCII", "html", `<meta charset="x-nope"><p>` + text[:3] + `</p>`, declares("x-nope", "UTF-8")},
		{"meta, not UTF-8", "html", latin1(meta), declares("utf-8-w/o-bom", "windows-1252")},
		{"meta after the byte order mark of UTF-8", "html", utf8BOM + meta, declares("utf-8-w/o-bom", "UTF-8")},
		{"meta after the byte order mark of UTF-16", "html", utf16LE(meta), declares("utf-8-w/o-bom", "utf-16le")},
		{"XML declaration, valid UTF-8", "xhtml", xdecl, declares("utf8-bom", "UTF-8")},
		{"XML declaration, not UTF-8", "xhtml", latin1(xdecl), declares("utf8-bom", "windows-1252")},
		{"XML declaration after the byte order mark of UTF-8", "xhtml", utf8BOM + xdecl, declares("utf8-bom", "UTF-8")},
		{"XML declaration after the byte order mark of UTF-16", "xhtml", utf16LE(xdecl), declares("utf8-bom", "utf-16le")},
		{"a label that is decoded", "html", latin1(strings.Replace(meta, "utf-8-w/o-bom", "windows-1252", 1)), ""},
		{"UTF-8 declared", "html", strings.Replace(meta, "utf-8-w/o-bom", "utf-8", 1), ""},
		{"UTF-8 declared after its byte order mark", "html", utf8BOM + strings.Replace(meta, "utf-8-w/o-bom", "utf-8", 1), ""},
		{"no declaration after a byte order mark", "html", utf8BOM + "<p>" + text + "</p>", ""},
	} {
		doc, err := extractWith(&Extractor{Format: c.format}, c.src)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := doc.Parts[0].Blocks[0].Text; got != text && got != text[:3] {
			t.Errorf("%s: text %q", c.name, got)
		}
		if got := charsetWarnings(doc); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// Extractor.Charset naming no encoding decoded here is said to be
// ignored when a byte order mark decides the encoding too (it was not
// said), in every format it applies to.
func TestUnknownCharsetGivenAfterByteOrderMark(t *testing.T) {
	const want = `the encoding "x-no-such" was given with the input and is not decoded; it was ignored`
	for _, c := range []struct{ format, src string }{
		{"html", "<p>café</p>"},
		{"xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>café</p></body></html>`},
		{"md", "café\n"},
		{"txt", "café\n"},
		{"csv", "a,b\ncafé,1\n"},
		{"json", `{"a": "café"}`},
		{"yaml", "a: café\n"},
		{"srt", "1\n00:00:01,000 --> 00:00:02,000\ncafé\n"},
	} {
		for _, bom := range []string{"", utf8BOM} {
			doc, err := extractWith(&Extractor{Format: c.format, Charset: " X-No-Such "}, bom+c.src)
			if err != nil {
				t.Errorf("%s: %v", c.format, err)
				continue
			}
			if got := charsetWarnings(doc); got != want {
				t.Errorf("%s, byte order mark %q:\n got %s\nwant %s", c.format, bom, got, want)
			}
			if !strings.Contains(allText(doc), "café") {
				t.Errorf("%s, byte order mark %q: text %q", c.format, bom, allText(doc))
			}
		}
	}
	// A label that is decoded gives way to the mark with no warning, as
	// before.
	doc, err := extractWith(&Extractor{Format: "html", Charset: "windows-1251"}, utf8BOM+"<p>café</p>")
	if err != nil || charsetWarnings(doc) != "" || doc.Parts[0].Blocks[0].Text != "café" {
		t.Errorf("a decoded label after a byte order mark: %v %q %s", err, charsetWarnings(doc), show(doc))
	}
}

// The chapters of an EPUB are read by the same rule, and the one warning
// of the publication says what they were read as: once when it is the
// same for all, else with each label.
func TestUnknownCharsetLabelInChapters(t *testing.T) {
	chapter := func(label, body string) string {
		return `<html xmlns="http://www.w3.org/1999/xhtml"><head><meta charset="` + label + `"/></head><body><p>` + body + `</p></body></html>`
	}
	doc := extractEPUB(t, chapterEPUB(t, []string{
		"c1.xhtml", chapter("x-foo", "café un"), "c2.xhtml", chapter("x-foo", "café deux"), "c3.xhtml", chapter("x-bar", "trois"),
	}, "", ""), nil)
	if got, want := charsetWarnings(doc), `3 chapters declare an encoding that is not decoded ("x-foo" in 2, "x-bar" in 1); they were read as UTF-8`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if got := doc.Parts[0].Blocks[0].Text; got != "café un" {
		t.Errorf("text %q", got)
	}
	doc = extractEPUB(t, chapterEPUB(t, []string{
		"c1.xhtml", chapter("x-foo", "café un"), "c2.xhtml", latin1(chapter("x-foo", "café deux")), "c3.xhtml", latin1(chapter("x-bar", "café trois")),
	}, "", ""), nil)
	if got, want := charsetWarnings(doc), `3 chapters declare an encoding that is not decoded ("x-foo" in 1, read as UTF-8; "x-foo" in 1, read as windows-1252; "x-bar" in 1, read as windows-1252)`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	for i, want := range []string{"café un", "café deux", "café trois"} {
		if got := doc.Parts[i].Blocks[0].Text; got != want {
			t.Errorf("chapter %d: text %q", i+1, got)
		}
	}
	doc = extractEPUB(t, chapterEPUB(t, []string{"c1.xhtml", chapter("x-foo", "café un")}, "", ""), nil)
	if got, want := charsetWarnings(doc), `the document declares the encoding "x-foo", which is not decoded; it was read as UTF-8`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// An XML member of an EPUB whose declaration names no encoding decoded
// here says so after a byte order mark too, with the encoding it was
// read as (it was not said).
func TestUnknownCharsetLabelInXMLMember(t *testing.T) {
	const decl = `<?xml version="1.0" encoding="x-unknown"?>`
	for _, c := range []struct{ name, opf, as string }{
		{"no byte order mark", opfOf(decl, "Café"), "UTF-8"},
		{"the byte order mark of UTF-8", utf8BOM + opfOf(decl, "Café"), "UTF-8"},
		{"the byte order mark of UTF-16", utf16LE(opfOf(decl, "Café")), "utf-16le"},
	} {
		doc := xmlEPUB(t, c.opf, ncxOf(`<?xml version="1.0"?>`, "un", "deux"))
		if doc.Metadata.Title != "Café" {
			t.Errorf("%s: title %q", c.name, doc.Metadata.Title)
		}
		want := `OEBPS/content.opf declares the encoding "x-unknown", which is not decoded, and was read as ` + c.as
		if got := strings.Join(docWarnings(doc, gofastcore.WarnInputRepaired), " | "); !strings.Contains(got, want) {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, want)
		}
	}
	doc := xmlEPUB(t, utf8BOM+opfOf(`<?xml version="1.0" encoding="utf-8"?>`, "Café"), ncxOf(`<?xml version="1.0"?>`, "un", "deux"))
	if got := docWarnings(doc, gofastcore.WarnInputRepaired); len(got) != 0 {
		t.Errorf("a decoded label after a byte order mark: %q", got)
	}
}

// An HTML document in a data: address is read by the same rule.
func TestUnknownCharsetLabelInDataAddress(t *testing.T) {
	doc := extract(t, `<iframe src="data:text/html,<meta charset=x-other><p>caf%C3%A9</p>"></iframe>`, nil)
	if got := strings.Join(blockTexts(doc.Parts[0]), "|"); got != "café" {
		t.Errorf("text %q", got)
	}
	if got, want := charsetWarnings(doc), `1 HTML document in a data: address declares an encoding that is not decoded ("x-other"); it was read as UTF-8`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	doc = extract(t, `<iframe src="data:text/html,<meta charset=x-other><p>caf%C3%A9</p>"></iframe><iframe src="data:text/html,<meta charset=x-more><p>caf%E9</p>"></iframe>`, nil)
	if got, want := charsetWarnings(doc), `1 HTML document in a data: address declares an encoding that is not decoded ("x-other"); it was read as UTF-8`+
		`; 1 HTML document in a data: address declares an encoding that is not decoded ("x-more"); it was read as windows-1252`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// The text is checked whole: a page that is not UTF-8 only far from its
// start is not read as UTF-8.
func TestUnknownCharsetLabelChecksAllTheText(t *testing.T) {
	src := `<meta charset="x-nope"><p>` + strings.Repeat("a", 2<<20) + "caf\xe9</p>"
	doc, err := (&Extractor{Format: "html"}).Extract(context.Background(), strings.NewReader(src), int64(len(src)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.Parts[0].Blocks[0].Text; !strings.HasSuffix(got, "café") {
		t.Errorf("text ends %q", got[len(got)-8:])
	}
	if got, want := charsetWarnings(doc), `the document declares the encoding "x-nope", which is not decoded; it was read as windows-1252`; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
