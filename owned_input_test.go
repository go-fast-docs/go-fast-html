// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
)

// TestOwnedInputUnchanged: bytes given up to the library
// (gofastcore.OwnedBytes) are read in place, in every format, and are
// not written to: they are the same after the reading as before it, and
// the document is the one a reader that copies gives. The inputs hold
// what is rewritten on the way to the text: control characters, code
// points from U+0080 to U+009F, carriage returns, references, ligatures,
// escapes, bytes in another encoding, and parts that are encoded or
// stored as they are. They are read by one goroutine, and by eight at a
// time from the same bytes, where the race detector finds a write; the
// library itself reads a document on one.
func TestOwnedInputUnchanged(t *testing.T) {
	// The tests' hook gives the library a copy of the input to read in
	// memory that cannot be written (TestMain): here it reads the input.
	defer func(f func([]byte) ([]byte, func())) { protectInput = f }(protectInput)
	protectInput = nil

	const odd = "a\x01b\u0096c\u0085 \ufb01n\r\nd\x0be &amp; &#146; &#0;"
	table := "<table><tr><td>1" + odd + "<tr><td><a href=' h\u0080 '>2</a></table>"
	page := "<title>T" + odd + "</title><h1 id='x\u0096'>H</h1><p title='" + odd + "'>" + odd + "<br>x</p>" + table +
		"<pre>" + odd + "</pre><script>s('" + odd + "')</script><iframe srcdoc='<p>" + odd + "'></iframe>" +
		"<iframe src='data:text/html,<p>%C2%96 caf%E9'></iframe><img src='data:image/gif;base64,R0lG\nODlhAQABAAAAACw='>"
	md := "---\r\ntitle: T\u0096\r\ntags: [a\x01, b]\r\n---\r\n# H\u0085\r\n\r\n" + odd + "\r\n\r\n| a | b\\|\u0096 |\r\n|---|---|\r\n| 1 | [l](h) |\r\n\r\n```go\r\nx\x01\u0096\r\n```\r\n\r\n- [x] i\tj\r\n\r\n<div>" + odd + "</div>\r\n"
	utf16 := []byte("\xff\xfe")
	for _, c := range "<p>caf\u00e9 \u0096 x</p>" {
		utf16 = append(utf16, byte(c), byte(c>>8))
	}
	chapter := xhtml("T\u0096", "<p>"+strings.NewReplacer("\x01", "", "\x0b", "", "&#0;", "").Replace(odd)+"</p><img src=\"i.png\" alt=\"i\"/>")
	stored := limittest.Zip(limittest.Member{Name: "mimetype", Data: []byte("application/epub+zip")},
		limittest.Member{Name: "META-INF/container.xml", Data: []byte(container)},
		limittest.Member{Name: "OEBPS/content.opf", Data: []byte(`<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>B` + "\u0096" + `</dc:title></metadata>` +
			`<manifest><item id="c" href="c.xhtml" media-type="application/xhtml+xml"/><item id="i" href="i.png" media-type="image/png"/></manifest><spine><itemref idref="c"/></spine></package>`)},
		limittest.Member{Name: "OEBPS/c.xhtml", Data: []byte(chapter)},
		limittest.Member{Name: "OEBPS/i.png", Data: pngPixel})
	raw := "From: <Saved by Blink>\r\nSubject: s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; type=\"text/html\"; boundary=B\r\n\r\n" +
		"--B\r\nContent-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: 8bit\r\nContent-Location: http://example.org/\r\n\r\n" + page + "\r\n--B--\r\n"

	for _, c := range []struct {
		name, format string
		src          []byte
	}{
		{"html", "html", []byte(page)},
		{"html, windows-1252", "html", []byte("<meta charset=windows-1252><p>5\x80 it\x92s\x01 \x81</p>")},
		{"html, UTF-16", "html", utf16},
		{"html, bytes that are not UTF-8", "html", []byte("<meta charset=utf-8><p>a\xff\xc2b</p>")},
		{"xhtml", "xhtml", []byte(chapter)},
		{"md", "md", []byte(md)},
		{"txt", "txt", []byte(odd + "\r\n\r\n" + odd + "\r\n")},
		{"csv", "csv", []byte("\xef\xbb\xbfsep=,\r\na,\"b\"\"" + odd + "\"\r\n" + "c\u0096,\x01\r\n")},
		{"tsv", "tsv", []byte("a\tb\u0085\r\nc\x01\td\r\n")},
		{"json", "json", []byte("\xef\xbb\xbf{\"k\\u0096\": \"a\u0096\\u0001\", \"r\": [{\"a\": \"\\n\x01\"}, {\"a\": \"\\ud83d\"}]}\r\n")},
		{"json, lines", "json", []byte("{\"a\": \"\u0096\"}\r\n{\"a\": \"\\t\"}\r\nnot JSON\r\n")},
		{"yaml", "yaml", []byte("k: a\u0096\x01\r\nl: \"\\N\\x96\"\r\nr:\r\n- a: 1\u0085\r\n- a: 'it''s'\r\n")},
		{"ipynb", "ipynb", []byte(nb(mdCell("a", md), codeCell("b", odd, map[string]any{"output_type": "display_data", "metadata": map[string]any{}, "data": map[string]any{"text/html": page}}),
			codeCell("c", "x", map[string]any{"output_type": "stream", "name": "stdout", "text": "50%\r100%\x1b[31m red\b\n"})))},
		{"srt", "srt", []byte("1\r\n00:00:01,000 --> 00:00:02,000\r\n<i>a\u0096</i>{\\an8}\x01\r\n")},
		{"vtt", "vtt", []byte("WEBVTT - h\u0096\r\n\r\n00:01.000 --> 00:02.000\r\n<v V\u0095>a\u0096 &amp; b\x01\r\n")},
		{"mht, quoted-printable and base64", "mht", []byte(chromeMHTML())},
		{"mht, a part as it is", "mht", []byte(raw)},
		{"epub", "epub", chapterEPUB(t, []string{"c1.xhtml", chapter}, "", "")},
		{"epub, members stored", "epub", stored},
	} {
		opts := &gofastcore.Options{Spans: true, Images: gofastcore.ImagesData}
		read := func(b []byte, owned bool) (string, error) {
			var r interface {
				ReadAt(p []byte, off int64) (int, error)
			} = bytes.NewReader(b)
			if owned {
				r = gofastcore.OwnedBytes(b)
			}
			doc, err := (&Extractor{Format: c.format}).Extract(context.Background(), r, int64(len(b)), opts)
			if err != nil {
				return "", err
			}
			js, err := json.Marshal(doc)
			return string(js), err
		}
		before := bytes.Clone(c.src)
		want, err := read(bytes.Clone(c.src), false)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		for _, n := range []int{1, 8} {
			var wg sync.WaitGroup
			errs := make([]error, n)
			for i := range n {
				wg.Go(func() {
					got, err := read(c.src, true)
					if err == nil && got != want {
						err = fmt.Errorf("the document differs:\n got %s\nwant %s", got, want)
					}
					errs[i] = err
				})
			}
			wg.Wait()
			for _, err := range errs {
				if err != nil {
					t.Errorf("%s, %d at a time: %v", c.name, n, err)
					break
				}
			}
			if !bytes.Equal(c.src, before) {
				t.Errorf("%s, %d at a time: the bytes given were written to:\n got %q\nwant %q", c.name, n, c.src, before)
				copy(c.src, before)
			}
		}
	}
}
