// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package blocks

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-core/rfc822"
)

// head is a JPEG that EXIF data turns, up to its pixels: n bytes.
func head(n int) []byte {
	b := []byte("\xFF\xD8\xFF\xE1\x00\x22Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	frame := "\xFF\xC0\x00\x0B\x08\x00\x20\x00\x40\x01\x01\x11\x00"
	for left := n - len(b) - len(frame); left > 0; left = n - len(b) - len(frame) {
		k := min(left, 60000)
		if left-k > 0 && left-k < 4 {
			k -= 4
		}
		b = append(append(b, 0xFF, 0xEC, byte((k-2)>>8), byte(k-2)), make([]byte, k-4)...)
	}
	return append(b, frame...)
}

// TestStoredHead: what is read of a picture for how it is turned tells the
// same as all of its data, wherever its pixels begin, and is no more than
// what the next step asks for.
func TestStoredHead(t *testing.T) {
	scan := append([]byte("\xFF\xDA\x00\x08\x01\x01\x00\x00\x3F\x00"), make([]byte, 100_000)...)
	for _, c := range []struct {
		n, asked int
		turned   bool
	}{
		{1000, 4 << 10, true}, {4<<10 - 4, 4 << 10, true}, {4<<10 - 3, 16 << 10, true}, {300_000, 1 << 20, true},
		{2 << 20, 4 << 20, true}, {4<<20 - 4, 4 << 20, true}, {4<<20 - 3, 4 << 20, false}, {4 << 20, 4 << 20, false}, {9 << 20, 4 << 20, false},
	} {
		data := append(head(c.n), scan...)
		asked := 0
		meta := StoredHead(t.Context(), func(n int) ([]byte, bool) {
			asked = n
			return data[:min(n, len(data))], n >= len(data)
		})
		all := StoredPicture(data)
		if turned := meta.Orientation != 0 && meta.Format != ""; asked != c.asked || turned != c.turned {
			t.Errorf("pixels at %d: asked for %d, %+v", c.n, asked, meta)
		}
		// With no format Delivery gives it as it is stored, and says why.
		if want := (picture.Stored{Width: 64, Height: 32, Orientation: all.Orientation, Kept: pastHead}); !c.turned && all != want || c.turned && all != meta {
			t.Errorf("pixels at %d: %+v, all of it %+v", c.n, meta, all)
		}
	}
	// A file that ends before its pixels, and one that is no picture.
	for _, data := range [][]byte{head(5000), head(4 << 20), []byte("GIF89a, or so"), nil} {
		n := 0
		meta := StoredHead(t.Context(), func(n_ int) ([]byte, bool) { n++; return data[:min(n_, len(data))], n_ >= len(data) })
		if all := StoredPicture(data); meta != all && (meta.Orientation != 0 || all.Format != "") || n > 6 {
			t.Errorf("%d bytes: %+v, all of it %+v, %d steps", len(data), meta, all, n)
		}
	}
	// Nothing is asked for once the context has ended.
	ctx, cancel := context.WithCancel(t.Context())
	n := 0
	StoredHead(ctx, func(n_ int) ([]byte, bool) {
		if n++; n == 2 {
			cancel()
		}
		return head(1 << 20)[:n_], false
	})
	if n != 2 {
		t.Errorf("asked %d times, for 2", n)
	}
}

// TestEncodedHead: the first n bytes are the first n of the whole, however
// much of the text is line breaks, or all.
func TestEncodedHead(t *testing.T) {
	want := strings.Repeat("0123456789", 5000)
	plain := func(s string) []byte { return []byte(strings.ReplaceAll(s, "\n", "")) }
	for _, text := range []string{want, strings.ReplaceAll(want, "", "\n")} {
		for _, n := range []int{1, 4096, 40_000, 49_998, 50_000, 60_000} {
			took := int64(0)
			got, all := EncodedHead(text, n, func(k int64) bool { took += k; return true }, plain)
			if !strings.HasPrefix(want, string(got)) || len(got) < min(n, len(want)) || all != (len(got) == len(want)) {
				t.Errorf("%d: %d bytes, all %v", n, len(got), all)
			}
			if took > int64(5*n+100) {
				t.Errorf("%d: took %d", n, took)
			}
		}
	}
	if got, all := EncodedHead(want, 10, func(int64) bool { return false }, plain); got != nil || !all {
		t.Errorf("with no budget: %q, %v", got, all)
	}
	// Base64 of which nothing is left after the first =.
	if got, all := EncodedHead([]byte("QUJD="+strings.Repeat("QUJD", 10_000)), 4096, func(int64) bool { return true }, rfc822.Base64); !bytes.Equal(got, []byte("ABC")) || !all {
		t.Errorf("%q, %v", got, all)
	}
}
