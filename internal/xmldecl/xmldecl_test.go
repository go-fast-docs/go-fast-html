// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package xmldecl

import (
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/charset"
)

func TestEncoding(t *testing.T) {
	for _, c := range []struct {
		in    string
		label string
		ok    bool
	}{
		{`<?xml version="1.0" encoding="ISO-8859-1"?><a/>`, "ISO-8859-1", true},
		{`<?xml version='1.0' encoding='windows-1251' standalone='yes'?>`, "windows-1251", true},
		{"<?xml\n version = \"1.0\"\tencoding = \"utf-16\" ?>", "utf-16", true},
		{`<?xml version="1.0"?><a/>`, "", false},
		{`<?xml version="1.0" encoding=""?>`, "", false},
		{`<?xml-stylesheet href="a.css"?>`, "", false},
		{` <?xml version="1.0" encoding="koi8-r"?>`, "", false},
		{`<?xml version="1.0" encoding="koi8-r"`, "", false},
		{`<?xml version=1.0 encoding="koi8-r"?>`, "", false},
		{`<html>`, "", false},
	} {
		label, ok := Encoding([]byte(c.in))
		if label != c.label || ok != c.ok {
			t.Errorf("%q: %q %v, want %q %v", c.in, label, ok, c.label, c.ok)
		}
	}
}

func TestDecode(t *testing.T) {
	for _, c := range []struct {
		in, out             string
		enc                 charset.Encoding
		invalid, disallowed int
		unsupported         string
	}{
		{"<a>\xe9t\xe9</a>", "<a>�t�</a>", charset.UTF8, 2, 0, ""},
		{"<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><a>\xe9t\xe9</a>", "<?xml version=\"1.0\" encoding=\"iso-8859-1\"?><a>été</a>", charset.Windows1252, 0, 0, ""},
		{"\xff\xfe<\x00a\x00/\x00>\x00", "<a/>", charset.UTF16LE, 0, 0, ""},
		{"\x00<\x00a\x00/\x00>", "<a/>", charset.UTF16BE, 0, 0, ""},
		{"\xef\xbb\xbf<a>\x01\x00</a>", "<a>��</a>", charset.UTF8, 0, 2, ""},
		{"<?xml version=\"1.0\" encoding=\"utf-16\"?><a/>", "<?xml version=\"1.0\" encoding=\"utf-16\"?><a/>", charset.UTF8, 0, 0, ""},
		{"<?xml version=\"1.0\" encoding=\"X-Nope\"?><a>\xe9</a>", "<?xml version=\"1.0\" encoding=\"X-Nope\"?><a>�</a>", charset.UTF8, 1, 0, "x-nope"},
	} {
		got := Decode([]byte(c.in), true)
		if string(got.B) != c.out || got.Enc != c.enc || got.Invalid != c.invalid || got.Disallowed != c.disallowed || got.Unsupported != c.unsupported {
			t.Errorf("%q: %+v (%q)", c.in, got, got.B)
		}
	}
	if got := Decode([]byte("<a>\x01</a>"), false); string(got.B) != "<a>\x01</a>" || got.Disallowed != 0 {
		t.Errorf("not xml: %+v", got)
	}
}

// A label that is no encoding decoded here decides nothing: text that
// is valid UTF-8 is read as UTF-8, any other as windows-1252; a
// character cut in two at the end of text cut at a limit does not count
// against it.
func TestUndecoded(t *testing.T) {
	r := Declared("x-nope", "")
	if !r.Unsupported || r.Enc != charset.Windows1252 || r.Declared != "x-nope" {
		t.Fatalf("declared: %+v", r)
	}
	for _, c := range []struct {
		src  string
		cut  bool
		want charset.Encoding
	}{
		{"caf\xc3\xa9", false, charset.UTF8},
		{"cafe", false, charset.UTF8},
		{"caf\xe9", false, charset.Windows1252},
		{"caf\xc3", false, charset.Windows1252},
		{"caf\xc3", true, charset.UTF8},
		{"caf\xe2\x82", true, charset.UTF8},
		{"caf\xe9 x", true, charset.Windows1252},
		{"", true, charset.UTF8},
	} {
		got := Undecoded([]byte(c.src), r, c.cut)
		if got.Enc != c.want || !got.Unsupported || got.Declared != "x-nope" {
			t.Errorf("%q, cut %v: %+v", c.src, c.cut, got)
		}
	}
	known := Declared("windows-1251", "")
	if got := Undecoded([]byte("cafe"), known, false); got != known {
		t.Errorf("a label that is decoded: %+v", got)
	}
}

// The label of a declaration that a byte order mark kept from being
// looked at.
func TestUndecodedLabel(t *testing.T) {
	for _, c := range []struct {
		text  string
		xhtml bool
		want  string
	}{
		{`<meta charset="X-Nope"><p>x</p>`, false, "x-nope"},
		{`<meta charset="utf-8"><p>x</p>`, false, ""},
		{`<p>x</p>`, false, ""},
		{`<?xml version="1.0" encoding="X-Nope"?><html/>`, true, "x-nope"},
		{`<?xml version="1.0" encoding="X-Nope"?><html/>`, false, ""},
		{`<?xml version="1.0" encoding="utf-8"?><html><meta charset="x-nope"/></html>`, true, ""},
		{`<?xml version="1.0"?><html><meta charset="x-nope"/></html>`, true, "x-nope"},
		{strings.Repeat(" ", 1100) + `<meta charset="x-nope">`, false, ""},
		{strings.Repeat("é", 511) + "x" + "é" + `<meta charset="x-nope">`, false, ""},
	} {
		if got := UndecodedLabel([]byte(c.text), c.xhtml); got != c.want {
			t.Errorf("%.60q, xhtml %v: %q, want %q", c.text, c.xhtml, got, c.want)
		}
	}
}
