// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package blocks

import (
	"bytes"
	"context"
	"image/jpeg"
	"image/png"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
)

// StoredPicture returns what a picture says of how a browser shows it, for
// picture.Marks.PlaceWeb: nothing for one that is neither a JPEG nor a PNG
// with EXIF data that turns it, which is shown as its file has it.
//
// How a picture is turned is read from its first maxHead bytes alone, so
// that it has the same ID whether its data is asked for or not. One whose
// pixels begin further on is not turned: it is given as it is stored, and
// Delivery says why (picture.Stored.Kept).
func StoredPicture(data []byte) picture.Stored {
	if len(data) >= maxHead {
		if _, whole := picture.Orientation(data[:maxHead]); !whole {
			s := storedPicture(data)
			if s.Orientation != 0 {
				s.Format = ""
				s.Kept = pastHead
			}
			return s
		}
	}
	return storedPicture(data)
}

func storedPicture(data []byte) (s picture.Stored) {
	s.Orientation, _ = picture.Orientation(data)
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8}):
		// Also one that is not turned can be of four inks.
		if cfg, err := jpeg.DecodeConfig(bytes.NewReader(data)); err == nil {
			s.Format, s.Width, s.Height = picture.Format("jpeg", cfg), cfg.Width, cfg.Height
		}
	case s.Orientation != 0:
		if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err == nil {
			s.Format, s.Width, s.Height = "png", cfg.Width, cfg.Height
		}
	}
	return s
}

// StoredHead is StoredPicture for a picture whose data is not asked for.
// head returns its first n bytes or more, and whether those are all. It is
// asked for more until what stands before the pixels is there, up to
// maxHead, and for a file that is neither a JPEG nor a PNG once. Nothing is
// asked for once ctx has ended: the caller then returns its error.
func StoredHead(ctx context.Context, head func(n int) (data []byte, all bool)) picture.Stored {
	for n := 4 << 10; ctx.Err() == nil; n = min(n*4, maxHead) {
		data, all := head(n)
		if len(data) > n {
			data, all = data[:n], false
		}
		switch _, whole := picture.Orientation(data); {
		case whole, all && len(data) < maxHead:
			return storedPicture(data)
		case all, n == maxHead:
			return picture.Stored{}
		}
	}
	return picture.Stored{}
}

// maxHead bounds what is read of a picture for what stands before its
// pixels: EXIF data, a colour profile, XMP. Of some 11,000 JPEGs and PNGs
// in 27,000 development files of all libraries, that is up to 664 KB,
// nearly all of it the colour profile of a printing process, and the EXIF
// data ends within the first 64 KiB.
const maxHead = 4 << 20

// pastHead says why a picture whose pixels begin past maxHead is given as it is stored.
const pastHead = "what stands before its pixels is more than 4 MiB"

// EncodedHead returns the first n bytes of a picture, or some more, that a
// file holds as the text s, and whether those are all. decode decodes a
// part of s from its beginning, and take takes the length of that from a
// budget. Where that has too few bytes, as much of s is line breaks or
// escapes, twice as much is decoded.
func EncodedHead[T string | []byte](s T, n int, take func(int64) bool, decode func(T) []byte) (data []byte, all bool) {
	for k := n/3*4 + n/16 + 8; ; k *= 2 {
		k = min(k, len(s))
		if !take(int64(k)) {
			return nil, true
		}
		if data = decode(s[:k]); k == len(s) {
			return data, true
		}
		// An escape that the cut goes through is left out (=4 of =4A).
		if data = data[:max(len(data)-2, 0)]; len(data) >= n {
			return data, false
		}
	}
}

// place makes img, the picture of n that the page's file holds, say how the
// page shows it.
func (w *walker) place(img *gofastcore.Image, n *dom.Node, s picture.Stored) {
	w.cfg.Marks.PlaceWeb(img, s, n.Untouched)
}
