// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-html/internal/blocks"
	"github.com/go-fast-docs/go-fast-html/internal/epub"
)

// The characters go-fast-core writes for code points from U+0080 to
// U+009F, made from their code points so that the sources hold none of
// them literally.
var (
	euro     = string(rune(0x20AC)) // U+0080
	ellipsis = string(rune(0x2026)) // U+0085
	apos     = string(rune(0x2019)) // U+0092
	bullet   = string(rune(0x2022)) // U+0095
	enDash   = string(rune(0x2013)) // U+0096
	noChar   = string(rune(0xFFFD)) // U+0081, U+008D, U+008F, U+0090, U+009D
)

// c1Warnings are the messages of text.c1_read_as_windows_1252, of the
// parts and of the document, in their order.
func c1Warnings(t *testing.T, doc *gofastcore.Document) []string {
	t.Helper()
	var out []string
	for _, w := range doc.AllWarnings() {
		if w.Code != gofastcore.WarnTextC1ReadAsWindows1252 {
			continue
		}
		if w.Severity != gofastcore.SeverityWarning {
			t.Errorf("severity %v, want warning", w.Severity)
		}
		out = append(out, w.Message)
	}
	return out
}

func readC1(t *testing.T, name string, src string, opts *gofastcore.Options) *gofastcore.Document {
	t.Helper()
	if opts == nil {
		opts = &gofastcore.Options{}
	}
	opts.Name = name
	doc, err := (&Extractor{}).Extract(t.Context(), strings.NewReader(src), int64(len(src)), opts)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if err := doc.Validate(); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return doc
}

// A code point from U+0080 to U+009F in the decoded text is read as the
// windows-1252 character of its value, and one of the five with none as
// U+FFFD (go-fast-core's rule for every library); U+0085 is the
// ellipsis, not white space and not a line end. The part says how many,
// in core's words, and counts none of them as a control character
// removed.
func TestC1ReadAsWindows1252(t *testing.T) {
	doc := readC1(t, "a.html", "<h1>Price 5\u0080</h1><p>it\u0092s \u0081 here\u0085</p><p>\u0085 and so</p>", nil)
	if got, want := docText(doc), "Price 5"+euro+"\nit"+apos+"s "+noChar+" here"+ellipsis+"\n"+ellipsis+" and so\n"; got != want {
		t.Errorf("text %q, want %q", got, want)
	}
	if got, want := c1Warnings(t, doc), []string{"4 characters in the range U+0080 to U+009F in the text were read as the windows-1252 characters they stand for (U+0080, for example, as the euro sign); 1 more with no windows-1252 character was replaced by U+FFFD"}; !reflect.DeepEqual(got, want) {
		t.Errorf("warnings %q, want %q", got, want)
	}
	if p, d := controlsWarned(doc); p != "" || d != "" {
		t.Errorf("counted as control characters removed: %q %q", p, d)
	}
	// A control character with no meaning as text is removed as before,
	// and said in core's words.
	doc = readC1(t, "a.html", "<p>a\x01b\u0096c</p>", nil)
	if got := docText(doc); got != "ab"+enDash+"c\n" {
		t.Errorf("text %q", got)
	}
	if p, _ := controlsWarned(doc); p != "1 control character with no meaning as text was removed from the text" {
		t.Errorf("removed: %q", p)
	}
	if got, want := c1Warnings(t, doc), []string{gofastcore.C1ReadAsWindows1252Message(1, 0, "")}; !reflect.DeepEqual(got, want) {
		t.Errorf("warnings %q, want %q", got, want)
	}
}

// A numeric character reference from &#128; to &#159; is the
// windows-1252 character by the HTML standard itself, and is not
// counted as a code point of the text read by core's rule. The five the
// standard leaves as they are, &#129; among them, are code points with
// no character in the text then, and are replaced and counted. A page
// in windows-1252 has the characters, and neither.
func TestC1NotTheStandardsOwn(t *testing.T) {
	doc := readC1(t, "a.html", "<p title='&#133;'>5&#128; it&#146;s &#x85; &#150;</p>", nil)
	if got, want := docText(doc), ellipsis+"\n5"+euro+" it"+apos+"s "+ellipsis+" "+enDash+"\n"; !sameLineSet(got, want) {
		t.Errorf("references: %q, want %q", got, want)
	}
	if got := c1Warnings(t, doc); got != nil {
		t.Errorf("references are counted: %q", got)
	}
	doc = readC1(t, "a.html", "<p>a&#129;b&#x9D;</p>", nil)
	if got := docText(doc); got != "a"+noChar+"b"+noChar+"\n" {
		t.Errorf("references to no character: %q", got)
	}
	if got, want := c1Warnings(t, doc), []string{gofastcore.C1ReadAsWindows1252Message(0, 2, "")}; !reflect.DeepEqual(got, want) {
		t.Errorf("references to no character: %q, want %q", got, want)
	}
	for _, label := range []string{"windows-1252", "iso-8859-1"} {
		doc = readC1(t, "a.html", "<meta charset="+label+"><p>5\x80 it\x92s \x85</p>", nil)
		if got := docText(doc); got != "5"+euro+" it"+apos+"s "+ellipsis+"\n" {
			t.Errorf("%s: %q", label, got)
		}
		if got := c1Warnings(t, doc); got != nil {
			t.Errorf("%s: counted: %q", label, got)
		}
	}
	// Bytes 0xC2 0x80 in a page in UTF-8 are the code point itself.
	doc = readC1(t, "a.html", "<meta charset=utf-8><p>5\xC2\x80</p>", nil)
	if got := c1Warnings(t, doc); len(got) != 1 || docText(doc) != "5"+euro+"\n" {
		t.Errorf("UTF-8: %q, %q", docText(doc), got)
	}
}

// sameLineSet reports whether a and b are the same lines in any order.
func sameLineSet(a, b string) bool {
	count := map[string]int{}
	for l := range strings.SplitSeq(a, "\n") {
		count[l]++
	}
	for l := range strings.SplitSeq(b, "\n") {
		count[l]--
	}
	for _, n := range count {
		if n != 0 {
			return false
		}
	}
	return true
}

// gives reports whether the document gives want in a string of its own:
// a text, label, cell, detail, attribute, name or metadata value.
func gives(doc *gofastcore.Document, want string) bool {
	js, _ := json.Marshal(doc)
	in, _ := json.Marshal(want)
	return strings.Contains(string(js), string(in[1:len(in)-1]))
}

// The same in every text the library gives: each place holds such code
// points, and each is read and counted, those of the metadata apart
// from those of the text.
func TestC1EveryPlace(t *testing.T) {
	const (
		text = ""
		meta = "the document's metadata and outline"
	)
	type warned struct {
		mapped, replaced int
		where            string
	}
	one := []warned{{1, 0, text}}
	book := func(chapters []string, nav, metadata string, files ...string) string {
		return string(chapterEPUB(t, chapters, nav, metadata, files...))
	}
	mht := func(subject, body string) string {
		return "From: <Saved by Blink>\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; type=\"text/html\"; boundary=B\r\n\r\n" +
			"--B\r\nContent-Type: text/html; charset=utf-8\r\nContent-Location: http://example.org/\r\n\r\n" + body + "\r\n--B--\r\n"
	}
	for _, p := range []struct {
		name, file, src string
		opts            *gofastcore.Options
		want            string
		warned          []warned
	}{
		{name: "a paragraph", file: "a.html", src: "<p>a\u0096b</p>", want: "a" + enDash + "b", warned: one},
		{name: "declared code", file: "a.html", src: "<pre>a\u0096b</pre>", want: "a" + enDash + "b", warned: one},
		{name: "a cell", file: "a.html", src: "<table><tr><td>a\u0096b</table>", want: "a" + enDash + "b", warned: one},
		{name: "an attribute's note", file: "a.html", src: "<p title='a\u0096b'>x</p>", want: "a" + enDash + "b", warned: one},
		{name: "alternative text", file: "a.html", src: "<p>x</p><img src=i.png alt='a\u0096b'>", want: "a" + enDash + "b", warned: one},
		{name: "a script", file: "a.html", src: "<p>x</p><script>say('a\u0096b')</script>", want: "a" + enDash + "b", warned: one},
		{name: "a comment", file: "a.html", src: "<p>x</p><!-- a\u0096b -->", want: "a" + enDash + "b", warned: one},
		{name: "a form value", file: "a.html", src: "<p>x</p><input type=hidden name=n value='a\u0096b'>", want: "a" + enDash + "b", warned: one},
		{name: "a formula", file: "a.html", src: "<p>x</p><math><mi>a\u0096b</mi></math>", want: "a" + enDash + "b", warned: one},
		{name: "a footnote", file: "a.html", src: "<p>x</p><aside role=doc-footnote>a\u0096b</aside>", want: "a" + enDash + "b", warned: one},
		{name: "a srcdoc document", file: "a.html", src: "<iframe srcdoc='<p>a\u0096b</p>'></iframe>", want: "a" + enDash + "b", warned: one},
		{name: "a title", file: "a.html", src: "<title>a\u0096b</title><p>x</p>", want: "a" + enDash + "b", warned: []warned{{1, 0, meta}}},
		{name: "a meta element", file: "a.html", src: "<meta name=description content='a\u0096b'><p>x</p>", want: "a" + enDash + "b", warned: []warned{{1, 0, meta}}},
		{name: "a title and the text", file: "a.html", src: "<title>a\u0096b</title><p>\u0081</p>", want: "a" + enDash + "b", warned: []warned{{0, 1, text}, {1, 0, meta}}},
		{name: "plain text", file: "a.txt", src: "a\u0096b", want: "a" + enDash + "b", warned: one},
		{name: "a Markdown paragraph", file: "a.md", src: "a\u0096b\n", want: "a" + enDash + "b", warned: one},
		{name: "a Markdown table", file: "a.md", src: "|a\u0096b|\n|-|\n", want: "a" + enDash + "b", warned: one},
		{name: "front matter", file: "a.md", src: "---\nk: a\u0096b\n---\nx\n", want: "a" + enDash + "b", warned: []warned{{1, 0, text}, {1, 0, meta}}},
		{name: "a CSV field", file: "a.csv", src: "a\u0096b,c\n", want: "a" + enDash + "b", warned: []warned{{1, 0, "the fields"}}},
		{name: "a JSON string", file: "a.json", src: "{\"k\": \"a\u0096b\"}", want: "a" + enDash + "b", warned: one},
		{name: "a record's value", file: "a.json", src: "[{\"k\": \"a\u0096b\"}, {\"k\": \"c\"}, {\"k\": \"d\"}]", want: "a" + enDash + "b", warned: one},
		{name: "a record's key", file: "a.json", src: "[{\"a\u0096b\": 1}, {\"a\u0096b\": 2}, {\"a\u0096b\": 3}]", want: "a" + enDash + "b", warned: one},
		{name: "a record's escaped value", file: "a.json", src: `[{"k": "a\u0096b"}, {"k": "c"}, {"k": "d"}]`, want: "a" + enDash + "b", warned: one},
		{name: "a YAML value", file: "a.yaml", src: "k: a\u0096b\n", want: "a" + enDash + "b", warned: one},
		{name: "a notebook's Markdown", file: "a.ipynb", src: nb(mdCell("a", "a\u0096b")), want: "a" + enDash + "b", warned: one},
		{name: "a notebook's code", file: "a.ipynb", src: nb(codeCell("a", "a\u0096b")), want: "a" + enDash + "b", warned: one},
		{name: "a notebook's output", file: "a.ipynb", src: nb(codeCell("a", "x", map[string]any{"output_type": "stream", "name": "stdout", "text": "a\u0096b"})), want: "a" + enDash + "b", warned: one},
		{name: "an MHTML page", file: "a.mht", src: mht("s", "<p>a\u0096b</p>"), want: "a" + enDash + "b", warned: one},
		{name: "an MHTML subject", file: "a.mht", src: mht("=?utf-8?B?YcKWYg==?=", "<p>x</p>"), want: "a" + enDash + "b", warned: []warned{{1, 0, meta}}},
		{name: "a SubRip cue", file: "a.srt", src: "1\n00:00:01,000 --> 00:00:02,000\na\u0096b\n", want: "a" + enDash + "b", warned: one},
		{name: "a WebVTT cue and its voice", file: "a.vtt", src: "WEBVTT\n\n00:01.000 --> 00:02.000\n<v V\u0095>a\u0096b\n", want: "V" + bullet, warned: []warned{{2, 0, text}}},
		{name: "a WebVTT header", file: "a.vtt", src: "WEBVTT - h\u0095\nKind: a\u0096b\n\n00:01.000 --> 00:02.000\nx\n", want: "a" + enDash + "b", warned: []warned{{2, 0, meta}}},
		{name: "an EPUB chapter", file: "a.epub", src: book([]string{"c1.xhtml", xhtml("T", "<p>a\u0096b</p>")}, "", ""), want: "a" + enDash + "b", warned: one},
		{name: "a chapter's title that is its name", file: "a.epub", src: book([]string{"c1.xhtml", xhtml("a\u0096b", "<p>x</p>")}, "", ""), want: "a" + enDash + "b", warned: []warned{{1, 0, "the chapter's title"}}},
		{name: "an EPUB's metadata", file: "a.epub", src: book([]string{"c1.xhtml", xhtml("T", "<p>x</p>")}, "", "<dc:subject>a\u0096b</dc:subject>"), want: "a" + enDash + "b", warned: []warned{{1, 0, meta}}},
		{name: "an EPUB's table of contents", file: "a.epub", src: book([]string{"c1.xhtml", xhtml("T", "<p>x</p>")}, navOf("<ol><li><a href='c1.xhtml'>a\u0096b</a></li></ol>"), ""), want: "a" + enDash + "b", warned: []warned{{1, 0, meta}}},
	} {
		doc := readC1(t, p.file, p.src, p.opts)
		if !gives(doc, p.want) {
			t.Errorf("%s: the document does not give %q: %s", p.name, p.want, show(doc))
		}
		var want []string
		for _, w := range p.warned {
			want = append(want, gofastcore.C1ReadAsWindows1252Message(w.mapped, w.replaced, w.where))
		}
		if got := c1Warnings(t, doc); !sameLineSet(strings.Join(got, "\n"), strings.Join(want, "\n")) {
			t.Errorf("%s: warnings %q, want %q", p.name, got, want)
		}
		js, _ := json.Marshal(doc)
		if strings.ContainsAny(string(js), "\u0081\u0095\u0096") {
			t.Errorf("%s: a code point from U+0080 to U+009F is in the document: %s", p.name, js)
		}
		if strings.Contains(warnCodes(doc), gofastcore.WarnTextControlCharactersRemoved) {
			t.Errorf("%s: counted as a control character removed", p.name)
		}
	}
}

// U+0085 is text, not white space and not a line end, where a value is
// trimmed or split before it is cleaned.
func TestU0085IsNotWhiteSpace(t *testing.T) {
	for _, c := range []struct{ name, file, src, want string }{
		{"the ends of a paragraph", "a.html", "<p>\u0085a\u0085</p>", ellipsis + "a" + ellipsis},
		{"a title", "a.html", "<title>\u0085a\u0085</title><p>x</p>", `"title":"` + ellipsis + "a" + ellipsis + `"`},
		{"a line of text", "a.txt", "a\u0085b\nc", "a" + ellipsis + "b"},
		{"a paragraph of text", "a.txt", "a\n\u0085\nb", ellipsis},
		{"a CSV field", "a.csv", "a\u0085,b\n\u0085,c\n", ellipsis},
		{"a CSV row", "a.csv", "a,b\n\u0085\n", ellipsis},
		{"a Markdown line", "a.md", "a\u0085\nb\n", "a" + ellipsis},
		{"a JSON value", "a.json", "{\"k\": \"\u0085a\"}", ellipsis + "a"},
		{"a cue's line", "a.srt", "1\n00:00:01,000 --> 00:00:02,000\na\n\u0085\nb\n", ellipsis},
	} {
		doc := readC1(t, c.file, c.src, nil)
		js, _ := json.Marshal(doc)
		if !strings.Contains(string(js), c.want) {
			t.Errorf("%s: %s does not give %q", c.name, js, c.want)
		}
	}
	// A number followed by it is not that number: no link relation
	// "canonical", no CSS display none.
	doc := readC1(t, "a.html", "<p style='display:none\u0085'>a</p>", nil)
	if d := doc.Parts[0].Blocks[0].Display; d != 0 {
		t.Errorf("display %v from a value that ends in U+0085", d)
	}
}

// A bound of the library's own is on the text as given: a value that
// cleaning writes longer than it read is cut to the bound, and said to be
// cut, and what is counted is the part given.
func TestC1WithinBounds(t *testing.T) {
	// 30,000 code points U+0080: 60,000 bytes read, within the bound of a
	// metadata value, and 90,000 written.
	many := strings.Repeat("\u0080", 30000)
	extra := func(key string) func(*gofastcore.Document) string {
		return func(d *gofastcore.Document) string { return d.Metadata.Extra[key] }
	}
	title := func(d *gofastcore.Document) string { return d.Metadata.Title }
	for _, c := range []struct {
		name, file, src string
		value           func(*gofastcore.Document) string
		limit           int
	}{
		{"a title", "a.html", "<title>" + many + "</title><p>x</p>", title, blocks.MaxMeta},
		{"a notebook's title", "a.ipynb", strings.Replace(nb(mdCell("a", "x")), `"Analysis"`, `"`+many+`"`, 1), title, blocks.MaxMeta},
		{"an EPUB's subject", "a.epub", string(chapterEPUB(t, []string{"c1.xhtml", xhtml("T", "<p>x</p>")}, "", "<dc:description>"+many+"</dc:description>")), extra("description"), epub.MaxMeta},
		{"a WebVTT header line", "a.vtt", "WEBVTT\nk: " + many + "\n\n00:01.000 --> 00:02.000\nx\n", extra("vtt.k"), blocks.MaxMeta},
	} {
		doc := readC1(t, c.file, c.src, nil)
		v := c.value(doc)
		if len(v) == 0 || len(v) > c.limit || len(v) < c.limit-4 || strings.Trim(v, euro) != "" {
			t.Errorf("%s: %d bytes, want euro signs up to %d", c.name, len(v), c.limit)
		}
		if !strings.Contains(warnCodes(doc), gofastcore.WarnLimitExceeded) {
			t.Errorf("%s: no limit.exceeded: %s", c.name, warnCodes(doc))
		}
		if got, want := c1Warnings(t, doc), gofastcore.C1ReadAsWindows1252Message(len(v)/len(euro), 0, "the document's metadata and outline"); len(got) != 1 || got[0] != want {
			t.Errorf("%s: %q, want %q", c.name, got, want)
		}
	}
	// A CSV field: 400,000 code points, 800,000 bytes read, within the
	// field's bound, and 1,200,000 written.
	doc := readC1(t, "a.csv", "a,"+strings.Repeat("\u0080", 400000)+"\n", nil)
	f := doc.Parts[0].Blocks[0].Table.Rows[0][1]
	if len(f) > MaxCSVField || len(f) < MaxCSVField-4 {
		t.Errorf("a field of %d bytes, the bound is %d", len(f), MaxCSVField)
	}
	if got, want := c1Warnings(t, doc), gofastcore.C1ReadAsWindows1252Message(len(f)/len(euro), 0, "the fields"); len(got) != 1 || got[0] != want {
		t.Errorf("a field: %q, want %q", got, want)
	}
}

// What a limit leaves out is not counted: a block there is no room for,
// the rows past the cut of a table, the part of a text past its cut.
func TestC1LeftOutByALimitNotCounted(t *testing.T) {
	long := strings.Repeat("x", 4000) + "\u0096\u0096"
	for _, c := range []struct{ name, file, src, where string }{
		{"a paragraph", "a.html", "<p>a\u0096</p><p>" + long + "</p>", ""},
		{"a row", "a.html", "<table><tr><td>a\u0096<tr><td>" + long + "</table>", ""},
		{"a paragraph of text", "a.txt", "a\u0096\n\n" + long, ""},
		{"a Markdown row", "a.md", "|a\u0096|\n|-|\n|" + long + "|\n", ""},
		{"a CSV row", "a.csv", "a\u0096,b\n" + long + ",c\n", "the fields"},
		{"a JSON text cut within", "a.json", "{\"a\": \"a\u0096\", \"b\": \"" + long + "\"}", ""},
		{"a YAML text cut within", "a.yaml", "a: a\u0096\nb: " + long + "\n", ""},
		{"a note", "a.html", "<p>a\u0096</p><p title='" + long + "'>b</p>", ""},
		{"a cue", "a.srt", "1\n00:00:01,000 --> 00:00:02,000\na\u0096\n\n2\n00:00:03,000 --> 00:00:04,000\n" + long + "\n", ""},
	} {
		doc := readC1(t, c.file, c.src, &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: 1000}})
		if !strings.Contains(warnCodes(doc), gofastcore.WarnLimitExceeded) {
			t.Fatalf("%s: not cut", c.name)
		}
		if got, want := c1Warnings(t, doc), gofastcore.C1ReadAsWindows1252Message(1, 0, c.where); len(got) != 1 || got[0] != want {
			t.Errorf("%s: %q, want %q\n%s", c.name, got, want, show(doc))
		}
	}
}
