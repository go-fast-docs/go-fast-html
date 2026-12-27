// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/picture"
)

// corners writes a JPEG of w by h with red, green, blue and yellow in its
// corners, left to right and then down, whose EXIF data states the
// orientation v, none for 0. head bytes of another segment stand before
// that, so that what decides stands far in.
func corners(t testing.TB, w, h, v, head int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, drawn(w, h), nil); err != nil {
		t.Fatal(err)
	}
	var before []byte
	for ; head > 0; head -= 60000 {
		n := min(head, 60000) + 2
		before = append(append(before, 0xFF, 0xEC, byte(n>>8), byte(n)), make([]byte, n-2)...)
	}
	if v > 0 {
		before = append(before, "\xFF\xE1\x00\x22Exif\x00\x00"+exifData(v)...)
	}
	return bytes.Join([][]byte{b.Bytes()[:2], before, b.Bytes()[2:]}, nil)
}

// exifData is EXIF data that states the orientation v.
func exifData(v int) string {
	return "MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00" + string(rune(v)) + "\x00\x00\x00\x00\x00\x00"
}

// cornersPNG is corners for a PNG.
func cornersPNG(t testing.TB, w, h, v, head int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, drawn(w, h)); err != nil {
		t.Fatal(err)
	}
	chunk := func(kind, p string) []byte {
		c := append(binary.BigEndian.AppendUint32(nil, uint32(len(p))), kind+p...)
		return binary.BigEndian.AppendUint32(c, crc32.ChecksumIEEE(c[4:]))
	}
	var before []byte
	if head > 0 {
		before = chunk("tEXt", "a\x00"+strings.Repeat("b", head))
	}
	if v > 0 {
		before = append(before, chunk("eXIf", exifData(v))...)
	}
	const at = 8 + 25 // the signature and the first chunk
	return bytes.Join([][]byte{b.Bytes()[:at], before, b.Bytes()[at:]}, nil)
}

func drawn(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			i := 0
			if 2*x >= w {
				i = 1
			}
			if 2*y >= h {
				i += 2
			}
			img.SetRGBA(x, y, []color.RGBA{{220, 30, 30, 255}, {30, 200, 30, 255}, {30, 30, 220, 255}, {230, 230, 40, 255}}[i])
		}
	}
	return img
}

// cornersOf returns the colours in the corners of a picture, as letters,
// and its size.
func cornersOf(t testing.TB, data []byte) string {
	t.Helper()
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	s := ""
	for _, p := range []image.Point{{2, 2}, {w - 3, 2}, {2, h - 3}, {w - 3, h - 3}} {
		r, g, b, _ := img.At(p.X, p.Y).RGBA()
		s += string("?brmgcyw"[r>>15<<1|g>>15<<2|b>>15])
	}
	return fmt.Sprintf("%s %dx%d", s, w, h)
}

// images returns the images of a document.
func images(doc *gofastcore.Document) (out []*gofastcore.Image) {
	for i := range doc.Parts {
		for j := range doc.Parts[i].Blocks {
			if img := doc.Parts[i].Blocks[j].Image; img != nil {
				out = append(out, img)
			}
		}
	}
	return out
}

// withPicture is a document of each kind that holds a picture: shown by its
// page twice, with sizes of the page's in tag, or stored beside the page.
var withPicture = []struct {
	name, format string
	// id is that of the picture as it is stored, "" for a hash.
	id, src string
	times   int
	file    func(t testing.TB, data []byte, tag string) string
}{
	{"a data: address", "html", "", "", 2, func(_ testing.TB, data []byte, tag string) string {
		return strings.Repeat(fmt.Sprintf(tag, "data:image/jpeg;base64,"+b64(string(data))), 2)
	}},
	{"a data: address in a frame", "html", "", "", 1, func(_ testing.TB, data []byte, tag string) string {
		return `<iframe srcdoc='` + fmt.Sprintf(tag, "data:image/jpeg;base64,"+b64(string(data))) + `'></iframe>`
	}},
	{"an MHTML file, base64", "mht", "https://example.org/a.jpg", "https://example.org/a.jpg", 2, func(_ testing.TB, data []byte, tag string) string {
		var lines strings.Builder
		for s := b64(string(data)); s != ""; {
			n := min(76, len(s))
			lines.WriteString(s[:n] + "\r\n")
			s = s[n:]
		}
		return mhtOf(strings.Repeat(fmt.Sprintf(tag, "a.jpg"), 2), "Content-Type: image/jpeg\r\nContent-Location: https://example.org/a.jpg\r\nContent-Transfer-Encoding: base64\r\n\r\n"+lines.String())
	}},
	{"an MHTML file, quoted-printable", "mht", "cid:p@x", "", 2, func(_ testing.TB, data []byte, tag string) string {
		var s strings.Builder
		for i, c := range data {
			if fmt.Fprintf(&s, "=%02X", c); i%24 == 23 {
				s.WriteString("=\r\n")
			}
		}
		return mhtOf(strings.Repeat(fmt.Sprintf(tag, "cid:p@x"), 2), "Content-Type: image/jpeg\r\nContent-ID: <p@x>\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n"+s.String())
	}},
	{"an MHTML file, beside the page", "mht", "https://example.org/a.jpg", "https://example.org/a.jpg", 1, func(_ testing.TB, data []byte, _ string) string {
		return mhtOf("<p>a</p>", "Content-Type: image/jpeg\r\nContent-Location: https://example.org/a.jpg\r\nContent-Transfer-Encoding: base64\r\n\r\n"+b64(string(data)))
	}},
	{"an MHTML file of a picture", "mht", "https://example.org/a.jpg", "https://example.org/a.jpg", 1, func(_ testing.TB, data []byte, _ string) string {
		return "From: <Saved by Blink>\r\nSnapshot-Content-Location: https://example.org/a.jpg\r\nContent-Type: multipart/related; type=\"image/jpeg\"; boundary=\"B\"\r\n\r\n" +
			"--B\r\nContent-Type: image/jpeg\r\nContent-Location: https://example.org/a.jpg\r\nContent-Transfer-Encoding: base64\r\n\r\n" + b64(string(data)) + "\r\n--B--\r\n"
	}},
	{"an EPUB", "epub", "OEBPS/img/a.jpg", "", 3, func(t testing.TB, data []byte, tag string) string {
		page := strings.Repeat(fmt.Sprintf(strings.ReplaceAll(tag, ">", "/>"), "img/a.jpg"), 2)
		return epubOf(t, page, page[:len(page)/2], data)
	}},
	{"an EPUB, beside its chapters", "epub", "OEBPS/img/a.jpg", "", 1, func(t testing.TB, data []byte, _ string) string {
		return epubOf(t, "<p>a</p>", "<p>b</p>", data)
	}},
	{"a notebook", "ipynb", "cell-1/attachment:a.jpg", "", 2, func(t testing.TB, data []byte, tag string) string {
		c := mdCell("a", strings.Repeat(fmt.Sprintf(tag, "attachment:a.jpg")+" ", 2))
		c["attachments"] = map[string]any{"a.jpg": map[string]any{"image/jpeg": b64(string(data))}}
		return nb(c)
	}},
	{"Markdown", "md", "", "", 2, func(_ testing.TB, data []byte, tag string) string {
		return strings.Repeat(fmt.Sprintf(tag, "data:image/jpeg;base64,"+b64(string(data)))+"\n\n", 2)
	}},
}

// epubOf is an EPUB of two chapters with a picture.
func epubOf(t testing.TB, one, two string, data []byte) string {
	page := func(s string) string {
		return `<html xmlns="http://www.w3.org/1999/xhtml"><body>` + s + `</body></html>`
	}
	return string(buildEPUB(t, "META-INF/container.xml", container, "OEBPS/content.opf",
		`<package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata/><manifest>`+
			`<item id="a" href="a.xhtml" media-type="application/xhtml+xml"/><item id="b" href="b.xhtml" media-type="application/xhtml+xml"/>`+
			`<item id="p" href="img/a.jpg" media-type="image/jpeg"/></manifest><spine><itemref idref="a"/><itemref idref="b"/></spine></package>`,
		"OEBPS/a.xhtml", page(one), "OEBPS/b.xhtml", page(two), "OEBPS/img/a.jpg", string(data)))
}

// checkPictures checks the pictures of one document of each kind that
// holds data: each is shown the times it should be, has the ID of the
// picture as it is stored and suffix after it, the size that the page gives
// it, and data the first time, which check looks at. Without data they are
// the same.
func checkPictures(t *testing.T, data []byte, tag, suffix string, sized bool, check func(name string, got []byte)) {
	t.Helper()
	for _, c := range withPicture {
		file := c.file(t, data, tag)
		doc := extractAs(t, c.format, file, &gofastcore.Options{Images: gofastcore.ImagesData})
		with, without := images(doc), images(extractAs(t, c.format, file, nil))
		if len(with) != c.times || len(without) != c.times {
			t.Fatalf("%s: %d and %d images, want %d", c.name, len(with), len(without), c.times)
		}
		for i, img := range with {
			id, src := c.id+suffix, c.src
			if c.id == "" {
				if id = img.ID; !strings.HasPrefix(id, "sha256:") || strings.TrimSuffix(id, suffix) != id[:7+32] {
					t.Errorf("%s: %s, want a hash and %q", c.name, id, suffix)
				}
			}
			if suffix == "" {
				src = ""
			}
			w, h := 0, 0
			if sized && c.times > 1 || sized && strings.Contains(c.name, "frame") {
				w, h = 30, 40
			}
			if img.ID != id || img.Src != src || img.Width != w || img.Height != h {
				t.Errorf("%s: %s, %q, %d by %d; want %s, %q, %d by %d", c.name, img.ID, img.Src, img.Width, img.Height, id, src, w, h)
			}
			if m := without[i]; m.ID != img.ID || m.Src != img.Src || m.Width != w || m.Height != h || m.Data != nil {
				t.Errorf("%s: without data %s, %q, %d by %d", c.name, m.ID, m.Src, m.Width, m.Height)
			}
			if i > 0 {
				if img.Data != nil {
					t.Errorf("%s: its data again", c.name)
				}
				continue
			}
			check(c.name, img.Data)
		}
		for _, b := range doc.Parts[len(doc.Parts)-1].Blocks {
			if b.Attrs[gofastcore.AttrStored] != "" && b.Attrs[gofastcore.AttrName] != c.id {
				t.Errorf("%s: it is named %s", c.name, b.Attrs[gofastcore.AttrName])
			}
		}
		for p, w := range doc.AllWarnings() {
			if w.Code == gofastcore.WarnImageAsStored || w.Code == gofastcore.WarnLimitExceeded {
				t.Errorf("%s: %v: %v", c.name, p != nil, w)
			}
		}
	}
}

// TestPictureAsShown: a JPEG or PNG is given as a browser shows it, turned by the
// orientation that its EXIF data states, in each kind of document that
// holds pictures, and the size the page gives it stays. One that is upright
// is the file's own bytes.
func TestPictureAsShown(t *testing.T) {
	const tag = `<img src="%s" alt="p" width="30" height="40">`
	for v, want := range []struct{ suffix, corners string }{
		{"", ""}, {"", ""}, {"-m", "gryb 64x32"}, {"-r180", "ybgr 64x32"}, {"-m180", "byrg 64x32"},
		{"-m270", "rbgy 32x64"}, {"-r90", "bryg 32x64"}, {"-m90", "ygbr 32x64"}, {"-r270", "gyrb 32x64"},
	} {
		for _, data := range [][]byte{corners(t, 64, 32, v, 0), cornersPNG(t, 64, 32, v, 0)} {
			checkPictures(t, data, tag, want.suffix, true, func(name string, got []byte) {
				if want.suffix == "" {
					if !bytes.Equal(got, data) {
						t.Errorf("%d, %s: other bytes than those of the file", v, name)
					}
				} else if shown := cornersOf(t, got); shown != want.corners || bytes.Contains(got, []byte("Exif")) || bytes.Contains(got, []byte("eXIf")) {
					t.Errorf("%d, %s: %s, want %s", v, name, shown, want.corners)
				}
			})
		}
	}
	// What decides stands far into the file.
	for _, data := range [][]byte{corners(t, 64, 32, 6, 200_000), cornersPNG(t, 64, 32, 6, 200_000)} {
		checkPictures(t, data, `<img src="%s">`, "-r90", false, func(name string, got []byte) {
			if shown := cornersOf(t, got); shown != "bryg 32x64" {
				t.Errorf("%s: %s", name, shown)
			}
		})
	}
}

// TestPictureInks: a JPEG of four inks is given as an RGB JPEG, with the ID
// it has as it is stored.
func TestPictureInks(t *testing.T) {
	data, err := os.ReadFile("testdata/cmyk.jpg")
	if err != nil {
		t.Fatal(err)
	}
	checkPictures(t, data, `<img src="%s" width=30 height=40>`, "", true, func(name string, got []byte) {
		cfg, format, err := image.DecodeConfig(bytes.NewReader(got))
		if err != nil || format != "jpeg" || cfg.ColorModel != color.YCbCrModel || cfg.Width != 23 || cfg.Height != 17 {
			t.Errorf("%s: a %s of %d by %d, %v", name, format, cfg.Width, cfg.Height, err)
		}
	})
}

// TestPictureUntouched: a picture that the page has shown as it is stored
// is, in an inline style of its own or of an element it is in, and its data
// says that it is upright. A style sheet is not read.
func TestPictureUntouched(t *testing.T) {
	data := corners(t, 64, 32, 6, 0)
	src := `src="data:image/jpeg;base64,` + b64(string(data)) + `"`
	for page, turned := range map[string]bool{
		`<img style="image-orientation: none" ` + src + `>`:                                                        false,
		`<div style="IMAGE-ORIENTATION:None!important;color:red"><p style="color:red"><img ` + src + `></p></div>`: false,
		`<div style="image-orientation:none"><img style="image-orientation: inherit" ` + src + `></div>`:           false,
		`<svg style="image-orientation: none"><image href` + src[3:] + ` /></svg>`:                                 false,
		`<div style="image-orientation:none"><img style="image-orientation: from-image" ` + src + `></div>`:        true,
		`<div style="image-orientation:none"><img style="image-orientation: revert" ` + src + `></div>`:            false,
		`<div style="image-orientation:none"><img style="image-orientation: 90deg" ` + src + `></div>`:             false,
		`<div style="image-orientation:none"><img style="image-orientation: initial" ` + src + `></div>`:           true,
		`<img style="image-orientation: 90deg" ` + src + `>`:                                                       true,
		`<img style="transform: none" ` + src + `>`:                                                                true,
		`<style>img { image-orientation: none }</style><img ` + src + `>`:                                          true,
		`<div style="image-orientation:none"></div><img ` + src + `>`:                                              true,
	} {
		img := images(extract(t, page, &gofastcore.Options{Images: gofastcore.ImagesData}))
		meta := images(extract(t, page, nil))
		if len(img) != 1 || len(meta) != 1 || meta[0].ID != img[0].ID {
			t.Fatalf("%.60s: %d images", page, len(img))
		}
		if turned {
			if got := cornersOf(t, img[0].Data); !strings.HasSuffix(img[0].ID, "-r90") || got != "bryg 32x64" {
				t.Errorf("%.60s: %s, %s", page, img[0].ID, got)
			}
			continue
		}
		upright := corners(t, 64, 32, 1, 0)
		if len(img[0].ID) != 7+32 || !bytes.Equal(img[0].Data, upright) {
			t.Errorf("%.60s: %s, not the file's bytes, upright", page, img[0].ID)
		}
	}
}

// TestPictureUntouchedArchive: in an MHTML file and an EPUB the page's
// image-orientation is followed for every picture of the archive, also for
// one whose address has another host, as Chromium 159 shows an MHTML file.
func TestPictureUntouchedArchive(t *testing.T) {
	data := corners(t, 64, 32, 6, 0)
	const page = `<img style="image-orientation:none" src="%s"/><img src="%[1]s"/>`
	for name, c := range map[string]struct{ format, file, id string }{
		"MHTML": {"mht", mhtOf(fmt.Sprintf(page, "https://other.example/a.jpg"), "Content-Type: image/jpeg\r\nContent-Location: https://other.example/a.jpg\r\nContent-Transfer-Encoding: base64\r\n\r\n"+b64(string(data))), "https://other.example/a.jpg"},
		"EPUB":  {"epub", epubOf(t, fmt.Sprintf(page, "img/a.jpg"), "<p>b</p>", data), "OEBPS/img/a.jpg"},
	} {
		img := images(extractAs(t, c.format, c.file, &gofastcore.Options{Images: gofastcore.ImagesData}))
		if len(img) != 2 || img[0].ID != c.id || img[1].ID != c.id+"-r90" {
			t.Fatalf("%s: %d images", name, len(img))
		}
		if !bytes.Equal(img[0].Data, corners(t, 64, 32, 1, 0)) || cornersOf(t, img[1].Data) != "bryg 32x64" {
			t.Errorf("%s: the first is not the file's bytes, upright, or the second not turned", name)
		}
	}
}

// TestPictureAsStored: a picture that is not made as it is shown is given
// as the file holds it, its ID an address of the web again, and the part
// says so.
func TestPictureAsStored(t *testing.T) {
	data := corners(t, 64, 32, 6, 0)
	file := func(data []byte) string {
		return mhtOf(`<img src=a.jpg width=30><img src=a.jpg width=5>`, "Content-Type: image/jpeg\r\nContent-Location: https://example.org/a.jpg\r\nContent-Transfer-Encoding: base64\r\n\r\n"+b64(string(data)))
	}
	for _, c := range []struct {
		name  string
		data  []byte
		why   string
		limit int64
	}{
		{"cut short", data[:bytes.Index(data, []byte{0xFF, 0xDA})+20], "the data of 2 images is not as the document shows them; of the first: the document turns or mirrors it, and it is not decoded: ", 0},
		{"no header", data[:60], "and its format is not decoded here: image/jpeg", 0},
		{"no room", data, "and it is not decoded: decoding it would take more than the limits allow", 16000 / gofastcore.PictureWork},
	} {
		doc := extractAs(t, "mht", file(c.data), &gofastcore.Options{Images: gofastcore.ImagesData, Limits: gofastcore.Limits{MaxDecodedBytes: c.limit}})
		got := images(doc)
		if len(got) != 2 || !bytes.Equal(got[0].Data, c.data) || got[1].Data != nil {
			t.Fatalf("%s: %d images, %d bytes", c.name, len(got), len(got[0].Data))
		}
		for i, w := range []int{30, 5} {
			if img := got[i]; img.ID != "https://example.org/a.jpg" || img.Src != "" || img.Width != w || img.Height != 0 {
				t.Errorf("%s: %s, %q, %d by %d", c.name, img.ID, img.Src, img.Width, img.Height)
			}
		}
		if w := warnings(doc, gofastcore.WarnImageAsStored); len(w) != 1 || !strings.Contains(w[0], c.why) {
			t.Errorf("%s: %q", c.name, w)
		}
		if w := warnings(doc, gofastcore.WarnLimitExceeded); (len(w) == 1) != (c.limit > 0) {
			t.Errorf("%s: %q", c.name, w)
		}
	}
}

// TestPictureNames: a picture whose name ends as that of a turned one does
// is another picture, and the address of one in the file still leads to it;
// that of a picture outside the file is left as it is.
func TestPictureNames(t *testing.T) {
	part := func(name string, data []byte) string {
		return "Content-Type: image/jpeg\r\nContent-Location: https://example.org/" + name + "\r\nContent-Transfer-Encoding: base64\r\n\r\n" + b64(string(data))
	}
	turned, other := corners(t, 64, 32, 6, 0), corners(t, 40, 40, 0, 0)
	src := mhtOf(`<img src=a><img src="a-r90"><img src="b-r90">`, part("a", turned), part("a-r90", other))
	for _, mode := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesData} {
		var got []string
		for _, img := range images(extractAs(t, "mht", src, &gofastcore.Options{Images: mode})) {
			got = append(got, strings.ReplaceAll(img.ID+" "+img.Address(), "https://example.org/", ""))
			if mode == gofastcore.ImagesData && len(got) == 2 && !bytes.Equal(img.Data, other) {
				t.Error("the second has the data of the first")
			}
		}
		if want := "a-r90 a|a-r90-r0 a-r90|b-r90 "; strings.Join(got, "|") != want {
			t.Errorf("%q, want %q", strings.Join(got, "|"), want)
		}
	}
}

// TestPictureAnyWorkers: many pictures are the same, each with its data in
// the same block, and so are the warnings, for any number of workers and
// under any limit.
func TestPictureAnyWorkers(t *testing.T) {
	var body strings.Builder
	for i := range 20 {
		data := corners(t, 40+i%5, 30, 1+i%8, 0)
		if i%5 == 4 {
			data = data[:len(data)-200]
		}
		fmt.Fprintf(&body, `<p>a</p><img src="data:image/jpeg;base64,%s" width=%d>`, b64(string(data)), i)
	}
	for _, limit := range []int64{0, 60_000, 30_000, 12_000} {
		var first []byte
		for _, workers := range []int{1, 2, 7} {
			doc := extract(t, body.String(), &gofastcore.Options{Images: gofastcore.ImagesData, Workers: workers, Limits: gofastcore.Limits{MaxDecodedBytes: limit}})
			js, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			if first == nil {
				first = js
			} else if !bytes.Equal(first, js) {
				t.Errorf("limit %d: %d workers give another document", limit, workers)
			}
			if limit == 0 && len(images(doc)) != 20 {
				t.Errorf("%d images", len(images(doc)))
			}
		}
	}
}

// TestPictureInLastPart: a picture of the last chapter, which is still
// being made when all is read, is there as the document shows it.
func TestPictureInLastPart(t *testing.T) {
	file := []byte(epubOf(t, "<p>a</p>", `<img src="img/a.jpg"/>`, corners(t, 1200, 900, 8, 0)))
	for _, workers := range []int{1, 4} {
		got := images(extractEPUB(t, file, &gofastcore.Options{Images: gofastcore.ImagesData, Workers: workers}))
		if len(got) != 1 || got[0].Data == nil {
			t.Fatalf("%d workers: %d images", workers, len(got))
		}
		if shown := cornersOf(t, got[0].Data); shown != "gyrb 900x1200" {
			t.Errorf("%d workers: %s", workers, shown)
		}
	}
}

// TestPictureAsShownCancelled: the end of the context while a picture is
// turned ends the reading.
func TestPictureAsShownCancelled(t *testing.T) {
	src := `<img src="data:image/jpeg;base64,` + base64.StdEncoding.EncodeToString(corners(t, 800, 600, 6, 0)) + `">`
	opts := &gofastcore.Options{Images: gofastcore.ImagesData, Workers: 1}
	ctx := &countedContext{Context: t.Context(), after: 1 << 30}
	if _, err := Extract(ctx, strings.NewReader(src), int64(len(src)), opts); err != nil {
		t.Fatal(err)
	}
	// The last looks are those of the writing of the picture.
	for _, left := range []int64{3, 10} {
		ended := &countedContext{Context: t.Context(), after: ctx.n.Load() - left}
		if _, err := Extract(ended, strings.NewReader(src), int64(len(src)), opts); !errors.Is(err, context.Canceled) {
			t.Errorf("ended %d looks before the end: %v", left, err)
		}
	}
}

// TestHeaderPastLimit: how a picture is turned is read from its first 4 MiB
// alone, in every container, so that its ID is the same with its data and
// without: where its pixels begin further on it is given as it is stored,
// which a warning says where it is turned.
func TestHeaderPastLimit(t *testing.T) {
	const far = 5 << 20
	first, last := corners(t, 64, 32, 6, 0), corners(t, 64, 32, 6, far)
	plain := corners(t, 64, 32, 0, far)
	const exif = 2 + 36 // the first bytes of first, with its EXIF data
	for _, p := range []struct {
		name  string
		data  []byte
		turns bool // past the limit
	}{
		{"EXIF first", slices.Concat(first[:exif], plain[2:]), true},
		{"EXIF last", last, true},
		{"no EXIF", plain, false},
		{"a PNG, EXIF last", cornersPNG(t, 64, 32, 6, far), true},
	} {
		done := map[string]bool{}
		for _, c := range withPicture {
			// With -short one document of each format, and two pictures.
			if c.format == "html" || c.format == "md" || testing.Short() && (done[c.format] || !strings.HasPrefix(p.name, "EXIF")) {
				continue
			}
			done[c.format] = true
			file := c.file(t, p.data, `<img src="%s">`)
			meta := images(extractAs(t, c.format, file, nil))
			doc := extractAs(t, c.format, file, &gofastcore.Options{Images: gofastcore.ImagesData})
			data := images(doc)
			if len(meta) != len(data) || len(data) == 0 {
				t.Fatalf("%s, %s: %d images, %d", c.name, p.name, len(meta), len(data))
			}
			for i := range data {
				if meta[i].ID != data[i].ID || strings.HasSuffix(data[i].ID, "-r90") {
					t.Errorf("%s, %s: ID %q, with data %q", c.name, p.name, meta[i].ID, data[i].ID)
				}
			}
			if !bytes.Equal(data[0].Data, p.data) {
				t.Errorf("%s, %s: not the bytes stored", c.name, p.name)
			}
			if said := countWarnings(doc, gofastcore.WarnImageAsStored); (said > 0) != p.turns {
				t.Errorf("%s, %s: %d warnings", c.name, p.name, said)
			}
			if p.turns {
				// The reason is the true one, for one picture and for several.
				const why = "the document turns or mirrors it, and what stands before its pixels is more than 4 MiB"
				one, more := "the data of 1 image is not as the document shows it: "+why, "the data of 2 images is not as the document shows them; of the first: "+why
				all := slices.Clone(doc.Warnings)
				for _, part := range doc.Parts {
					all = append(all, part.Warnings...)
				}
				var seen []string
				for _, w := range all {
					if w.Code == gofastcore.WarnImageAsStored {
						seen = append(seen, w.Message)
					}
				}
				for _, m := range seen {
					if m != one && m != more {
						t.Errorf("%s, %s: image.as_stored says %q, want %q or %q", c.name, p.name, m, one, more)
					}
				}
			}
		}
	}
}

func countWarnings(doc *gofastcore.Document, code string) (n int) {
	all := slices.Clone(doc.Warnings)
	for _, p := range doc.Parts {
		all = append(all, p.Warnings...)
	}
	for _, w := range all {
		if w.Code == code {
			n++
		}
	}
	return n
}

// TestPictureNoData: a picture whose data could not be read has the ID that
// it has where its data is not asked for.
func TestPictureNoData(t *testing.T) {
	photo := append(corners(t, 64, 32, 6, 0), make([]byte, 50_000)...)
	for _, c := range withPicture {
		if c.format == "html" || c.format == "md" {
			continue
		}
		file := c.file(t, photo, `<img src="%s">`)
		opts := gofastcore.Options{Limits: gofastcore.Limits{MaxDecodedBytes: 20_000}}
		meta := images(extractAs(t, c.format, file, &opts))
		opts.Images = gofastcore.ImagesData
		data := images(extractAs(t, c.format, file, &opts))
		if len(meta) != c.times || len(data) == 0 || len(data) > len(meta) { // a chapter after a picture is past the limit too
			t.Fatalf("%s: %d images, %d", c.name, len(meta), len(data))
		}
		for i := range data {
			if data[i].Data != nil || meta[i].ID != data[i].ID || !strings.HasSuffix(meta[i].ID, "-r90") {
				t.Errorf("%s: ID %q, with data asked for %q, %d bytes", c.name, meta[i].ID, data[i].ID, len(data[i].Data))
			}
		}
	}
	// A damaged member, shown by a chapter and not.
	for _, page := range []string{`<img src="img/a.jpg"/>`, "<p>a</p>"} {
		file := epubOf(t, page, "<p>b</p>", photo)
		sum := string(binary.LittleEndian.AppendUint32(nil, crc32.ChecksumIEEE(photo)))
		if !strings.Contains(file, sum) {
			t.Fatal("no checksum")
		}
		file = strings.ReplaceAll(file, sum, "\x01\x02\x03\x04")
		for _, mode := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesData} {
			img := images(extractAs(t, "epub", file, &gofastcore.Options{Images: mode}))
			if len(img) != 1 || img[0].Data != nil || img[0].ID != "OEBPS/img/a.jpg-r90" {
				t.Errorf("a damaged member, images %d: %+v", mode, img)
			}
		}
	}
}

// TestPictureHeadOnce: what an EPUB has decompressed for the orientation of
// its pictures is each byte once, also of a member that has many names, and
// no more than 4 MiB of one whose header does not end.
func TestPictureHeadOnce(t *testing.T) {
	endless := append([]byte{0xFF, 0xD8}, bytes.Repeat([]byte{0xFF, 0xEC, 0, 2}, 5<<20/4)...)
	for _, c := range []struct {
		name   string
		data   []byte
		names  int
		member int64 // what one takes
	}{
		{"a header of 20,000 bytes", corners(t, 640, 320, 6, 20_000), 1, 64 << 10},
		{"a header without end", endless, 1, 4 << 20},
		{"the same of 384 names", endless, 384, 4 << 20},
	} {
		ctx, budget := gofastcore.WithDecodeBudget(t.Context(), gofastcore.Limits{}, 1<<30)
		room := budget.PictureLeft()
		file := epubOfNames(t, c.data, c.names)
		doc, err := Extract(ctx, strings.NewReader(file), int64(len(file)), nil)
		if err != nil {
			t.Fatal(err)
		}
		if n := len(images(doc)); n != c.names {
			t.Fatalf("%s: %d images", c.name, n)
		}
		if took := room - budget.PictureLeft(); took != c.member+picture.Floor {
			t.Errorf("%s: %d bytes decompressed, want %d", c.name, took, c.member+picture.Floor)
		}
	}
}

// epubOfNames is an EPUB whose directory has one picture under many names,
// shown by no chapter.
func epubOfNames(t testing.TB, data []byte, names int) string {
	t.Helper()
	var items strings.Builder
	for i := range names {
		fmt.Fprintf(&items, `<item id="p%d" href="%04d.jpg" media-type="image/jpeg"/>`, i, i)
	}
	file := buildEPUB(t, "META-INF/container.xml", strings.ReplaceAll(container, "OEBPS/", ""), "content.opf",
		`<package xmlns="http://www.idpf.org/2007/opf" version="3.0"><metadata/><manifest><item id="a" href="a.xhtml" media-type="application/xhtml+xml"/>`+
			items.String()+`</manifest><spine><itemref idref="a"/></spine></package>`,
		"a.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>a</p></body></html>`, "0000.jpg", string(data))
	// The picture is the last of the directory.
	entry := bytes.LastIndex(file, []byte("PK\x01\x02"))
	end := bytes.LastIndex(file, []byte("PK\x05\x06"))
	if entry < 0 || end < entry || !bytes.Contains(file[entry:end], []byte("0000.jpg")) {
		t.Fatal("not the picture")
	}
	one, tail := bytes.Clone(file[entry:end]), bytes.Clone(file[end:])
	for i := 1; i < names; i++ {
		file = append(file[:end], bytes.Replace(one, []byte("0000.jpg"), fmt.Appendf(nil, "%04d.jpg", i), 1)...)
		end = len(file)
	}
	for _, at := range []int{8, 10} {
		binary.LittleEndian.PutUint16(tail[at:], binary.LittleEndian.Uint16(tail[at:])+uint16(names-1))
	}
	binary.LittleEndian.PutUint32(tail[12:], binary.LittleEndian.Uint32(tail[12:])+uint32((names-1)*len(one)))
	return string(append(file[:end], tail...))
}

// TestContainersCancelled: where the context ends while a file that holds
// pictures is read, also while it looks at their headers or lists what its
// pages do not show, Extract returns its error, and no document that lacks
// something and does not say so.
func TestContainersCancelled(t *testing.T) {
	photo := corners(t, 64, 32, 6, 200_000)
	for _, c := range withPicture {
		if c.format != "epub" && c.format != "mht" && c.format != "ipynb" {
			continue
		}
		file := c.file(t, photo, `<img src="%s">`)
		for _, images := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesData} {
			e, opts := &Extractor{Format: c.format}, &gofastcore.Options{Images: images, Workers: 1}
			whole := &countedContext{Context: t.Context(), after: 1 << 30}
			if _, err := e.Extract(whole, strings.NewReader(file), int64(len(file)), opts); err != nil {
				t.Fatal(err)
			}
			step := int64(1)
			if testing.Short() {
				step = 5
			}
			for after := int64(0); after < whole.n.Load(); after += step {
				ended := &countedContext{Context: t.Context(), after: after}
				if _, err := e.Extract(ended, strings.NewReader(file), int64(len(file)), opts); !errors.Is(err, context.Canceled) {
					t.Errorf("%s, images %d: ended at look %d of %d: %v", c.name, images, after, whole.n.Load(), err)
				}
			}
		}
	}
}

// TestHeaderCancelled: a context that ends while the header of a picture is
// read, here one without end, ends that at the next step, and Extract
// returns its error: what it has then is no whole document.
func TestHeaderCancelled(t *testing.T) {
	endless := append([]byte{0xFF, 0xD8}, bytes.Repeat([]byte{0xFF, 0xEC, 0, 2}, 1<<20/4)...)
	for _, c := range withPicture {
		if c.format == "html" || c.format == "md" {
			continue
		}
		file := c.file(t, endless, `<img src="%s">`)
		ctx, budget := gofastcore.WithDecodeBudget(t.Context(), gofastcore.Limits{}, 1<<30)
		room := budget.PictureLeft()
		ended := &endingContext{Context: ctx, over: func() bool { return budget.PictureLeft() < room }}
		if _, err := (&Extractor{Format: c.format}).Extract(ended, strings.NewReader(file), int64(len(file)), nil); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v", c.name, err)
		}
		if took := room - budget.PictureLeft(); took == 0 || took > 50_000 {
			t.Errorf("%s: %d bytes decoded", c.name, took)
		}
	}
}

// endingContext ends once over is true.
type endingContext struct {
	context.Context
	over func() bool
}

func (c *endingContext) Err() error {
	if c.over() {
		return context.Canceled
	}
	return nil
}

// countedContext ends after a number of looks at it (Err).
type countedContext struct {
	context.Context
	n     atomic.Int64
	after int64
}

func (c *countedContext) Err() error {
	if c.n.Add(1) > c.after {
		return context.Canceled
	}
	return nil
}

// TestPictureLookedAtOnce: what stands before the pixels of a picture is
// gone over once, however often the page shows it: here 4 MiB of chunks of
// a PNG, 10,000 times.
func TestPictureLookedAtOnce(t *testing.T) {
	plain := cornersPNG(t, 8, 8, 0, 0)
	chunk := []byte("\x00\x00\x00\x00eXIf")
	chunk = binary.BigEndian.AppendUint32(chunk, crc32.ChecksumIEEE([]byte("eXIf"))+1) // a wrong checksum: passed over
	data := bytes.Join([][]byte{plain[:33], bytes.Repeat(chunk, 4<<20/len(chunk)), plain[33:]}, nil)
	file := mhtOf(strings.Repeat("<img src=a.png>", 10_000), "Content-Type: image/png\r\nContent-Location: https://example.org/a.png\r\nContent-Transfer-Encoding: binary\r\n\r\n"+string(data))
	for _, images := range []gofastcore.ImageMode{gofastcore.ImagesMeta, gofastcore.ImagesData} {
		start := time.Now()
		extractAs(t, "mht", file, &gofastcore.Options{Images: images})
		// Going over it each time takes 13 seconds.
		if took := time.Since(start); took > 4*time.Second {
			t.Errorf("%v: %v", images, took)
		}
	}
}
