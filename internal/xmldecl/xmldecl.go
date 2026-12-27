// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

// Package xmldecl decides the character encoding of an XML document as
// XML 1.0 (appendix F) and the XHTML parsers of browsers do: a byte order
// mark, else UTF-16 by a first '<' with a zero byte beside it, else the
// encoding its XML declaration names, else UTF-8. It serves the members
// of an EPUB that are XML (container.xml, the package document, the NCX,
// the navigation document, encryption.xml) and the encoding sniffing of
// XHTML pages, whose declaration names their encoding.
package xmldecl

import (
	"bytes"
	"math"
	"unicode/utf8"

	"github.com/go-fast-docs/go-fast-core/charset"
	"github.com/go-fast-docs/go-fast-core/clean"
)

// Encoding returns the label the encoding declaration of b's XML
// declaration gives, as written but held to 64 bytes, and whether b
// begins with an XML declaration ("<?xml" and white space, up to "?>")
// that has one. A byte order mark before it is the caller's to skip.
func Encoding(b []byte) (string, bool) {
	if len(b) < 6 || !bytes.HasPrefix(b, []byte("<?xml")) || !space(b[5]) {
		return "", false
	}
	end := bytes.Index(b, []byte("?>"))
	if end < 0 {
		return "", false
	}
	d := b[5:end]
	for {
		i := 0
		for i < len(d) && space(d[i]) {
			i++
		}
		n := i
		for n < len(d) && (d[n] >= 'a' && d[n] <= 'z' || d[n] >= 'A' && d[n] <= 'Z') {
			n++
		}
		if n == i {
			return "", false
		}
		name := string(d[i:n])
		for n < len(d) && space(d[n]) {
			n++
		}
		if n == len(d) || d[n] != '=' {
			return "", false
		}
		n++
		for n < len(d) && space(d[n]) {
			n++
		}
		if n == len(d) || d[n] != '"' && d[n] != '\'' {
			return "", false
		}
		q := d[n]
		v := bytes.IndexByte(d[n+1:], q)
		if v < 0 {
			return "", false
		}
		value := d[n+1 : n+1+v]
		if name == "encoding" {
			if len(value) > 64 {
				value = value[:64]
			}
			return string(value), len(value) > 0
		}
		d = d[n+2+v:]
	}
}

func space(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// Declared is the result of sniffing for a page whose XML declaration
// names label, transport being the label of the caller that was not
// decoded and ignored (charset.Result.Transport): the encoding it names,
// with From charset.FromMeta and the label as Declared, lowercased. A
// label that names no encoding decoded here is Unsupported, with
// windows-1252 as Enc, as a <meta> declaration's is, for Undecoded to
// decide by the text; UTF-16 named in a
// declaration that reads as ASCII is a mislabel, read as UTF-8 as the
// HTML standard reads such a <meta>.
func Declared(label, transport string) charset.Result {
	r := charset.Result{From: charset.FromMeta, Declared: string(bytes.ToLower(clean.TrimSpaceBytes([]byte(label)))), Transport: transport}
	enc, ok := charset.Lookup(label)
	switch {
	case !ok:
		r.Enc, r.Unsupported = charset.Windows1252, true
	case enc == charset.UTF16LE || enc == charset.UTF16BE:
		r.Enc = charset.UTF8
	default:
		r.Enc = enc
	}
	return r
}

// Undecoded decides the encoding of src, whose declaration names a label
// that is no encoding decoded here (r.Unsupported): such a label decides
// nothing, as in go-fast-xml. Text that is valid UTF-8 is read as UTF-8;
// any other is read as windows-1252, as r has it. The label stays in
// r.Declared and r.Unsupported stays set, for the caller to report with
// the encoding read. An r that is not Unsupported is returned as it is.
// cut says that src is the start of a text cut off at a limit: a
// character cut in two at its end does not count against it.
func Undecoded(src []byte, r charset.Result, cut bool) charset.Result {
	if !r.Unsupported {
		return r
	}
	if cut {
		for n := len(src) - 1; n >= 0 && n >= len(src)-utf8.UTFMax; n-- {
			if utf8.RuneStart(src[n]) {
				if !utf8.FullRune(src[n:]) {
					src = src[:n]
				}
				break
			}
		}
	}
	if utf8.Valid(src) {
		r.Enc = charset.UTF8
	}
	return r
}

// UndecodedXML returns the label the XML declaration of the document
// whose text, decoded, is text names, when it is no encoding decoded
// here, lowercased; else "". It is for a document whose byte order mark
// or first bytes decided its encoding, so that its declaration was not
// looked at.
func UndecodedXML(text []byte) string {
	if label, ok := Encoding(text); ok {
		if d := Declared(label, ""); d.Unsupported {
			return d.Declared
		}
	}
	return ""
}

// UndecodedLabel is UndecodedXML for a page: the label of its XML
// declaration when it is XHTML and has one that names an encoding, else
// of the <meta> declaration the HTML standard's prescan finds in the
// first 1024 bytes, as the page is read with no byte order mark.
func UndecodedLabel(text []byte, xhtml bool) string {
	if xhtml {
		if _, ok := Encoding(text); ok {
			return UndecodedXML(text)
		}
	}
	if len(text) > 1024 {
		n := 1024
		for n > 0 && !utf8.RuneStart(text[n]) {
			n-- // no character cut in two
		}
		text = text[:n]
	}
	if r := charset.SniffHTML(text, ""); r.Unsupported {
		return r.Declared
	}
	return ""
}

// Text is an XML document decoded to UTF-8.
type Text struct {
	// B is the text. It holds no byte order mark.
	B []byte
	// Enc is the encoding it was read in.
	Enc charset.Encoding
	// Invalid counts the byte sequences not valid in Enc, and Disallowed
	// the characters XML does not allow in a document (the controls but
	// tab and the line ends, U+FFFE, U+FFFF; counted only when Decode was
	// asked to), each read as U+FFFD.
	Invalid, Disallowed int
	// Unsupported is the label of a declared encoding not decoded here,
	// lowercased: the document was read as its byte order mark or first
	// bytes say, else as UTF-8 (Enc).
	Unsupported string
}

// Decode decodes the XML document b to UTF-8: in the encoding its byte
// order mark, else its first character, else its declaration names, else
// UTF-8. What is not valid in that encoding is read as U+FFFD and
// counted; with xml, so is what XML does not allow, so that an XML decoder
// (encoding/xml, which stops at either) reads the whole document.
func Decode(b []byte, xml bool) Text {
	r := Sniff(b)
	t := Text{Enc: r.Enc}
	if r.Unsupported {
		t.Unsupported = r.Declared
		r.Enc, r.Unsupported = charset.UTF8, false
		t.Enc = charset.UTF8
	}
	out, _, invalid, _ := charset.Decode(b, r, math.MaxInt64)
	t.B, t.Invalid = out, invalid
	if r.From != charset.FromMeta {
		// A byte order mark or the first bytes decided: the declaration
		// was not looked at, and a label in it that is no encoding
		// decoded here is reported all the same.
		t.Unsupported = UndecodedXML(out)
	}
	if xml {
		t.B, t.Disallowed = allowed(out)
	}
	return t
}

// Sniff decides the encoding of the XML document b, as Decode reads it.
func Sniff(b []byte) charset.Result {
	switch {
	case bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}):
		return charset.Result{Enc: charset.UTF8, From: charset.FromBOM, BOM: 3}
	case bytes.HasPrefix(b, []byte{0xFE, 0xFF}):
		return charset.Result{Enc: charset.UTF16BE, From: charset.FromBOM, BOM: 2}
	case bytes.HasPrefix(b, []byte{0xFF, 0xFE}):
		return charset.Result{Enc: charset.UTF16LE, From: charset.FromBOM, BOM: 2}
	case len(b) >= 2 && b[0] == '<' && b[1] == 0:
		return charset.Result{Enc: charset.UTF16LE, From: charset.FromDetected}
	case len(b) >= 2 && b[0] == 0 && b[1] == '<':
		return charset.Result{Enc: charset.UTF16BE, From: charset.FromDetected}
	}
	if label, ok := Encoding(b); ok {
		return Declared(label, "")
	}
	return charset.Result{Enc: charset.UTF8, From: charset.FromDetected}
}

// allowed replaces the characters XML does not allow in b, valid UTF-8,
// with U+FFFD in a copy, and counts them; it returns b itself when there
// are none.
func allowed(b []byte) ([]byte, int) {
	first := -1
	for i := 0; i < len(b); {
		r, n := utf8.DecodeRune(b[i:])
		if !xmlChar(r) {
			first = i
			break
		}
		i += n
	}
	if first < 0 {
		return b, 0
	}
	out := append(make([]byte, 0, len(b)+16), b[:first]...)
	count := 0
	for i := first; i < len(b); {
		r, n := utf8.DecodeRune(b[i:])
		if xmlChar(r) {
			out = append(out, b[i:i+n]...)
		} else {
			out = utf8.AppendRune(out, utf8.RuneError)
			count++
		}
		i += n
	}
	return out, count
}

// xmlChar reports whether XML 1.0 allows r in a document (its Char
// production). U+FFFD, which stands for what could not be decoded, is
// allowed.
func xmlChar(r rune) bool {
	return r == 0x09 || r == 0x0A || r == 0x0D ||
		r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= 0x10FFFF
}
