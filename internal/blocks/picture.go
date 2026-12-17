package blocks

import (
	"bytes"
	"image/jpeg"
	"image/png"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/picture"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
)

// StoredPicture returns what a picture says of how a browser shows it, for
// picture.Marks.PlaceWeb: nothing for one that is neither a JPEG nor a PNG
// with EXIF data that turns it, which is shown as its file has it.
func StoredPicture(data []byte) picture.Stored {
	s, _ := storedPicture(data)
	return s
}

// storedPicture is StoredPicture for the first bytes of a picture. whole
// reports whether they have all that stands before its pixels, where it
// says so.
func storedPicture(data []byte) (s picture.Stored, whole bool) {
	s.Orientation, whole = picture.Orientation(data)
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
	return s, whole
}

// StoredHead is StoredPicture for a picture whose data is not asked for.
// head returns its first n bytes, and whether those are all. It is asked
// for more until what stands before the pixels is there, up to maxHead,
// and for a file that is neither a JPEG nor a PNG once.
func StoredHead(head func(n int) (data []byte, all bool)) picture.Stored {
	for n := 4 << 10; ; n *= 4 {
		data, all := head(n)
		if s, whole := storedPicture(data); whole || all || n >= maxHead {
			return s
		}
	}
}

// maxHead bounds what is read of a picture for what stands before its
// pixels, where EXIF data comes first.
const maxHead = 16 << 20

// place makes img, the picture of n that the page's file holds, say how the
// page shows it.
func (w *walker) place(img *gofastcore.Image, n *dom.Node, s picture.Stored) {
	w.cfg.Marks.PlaceWeb(img, s, n.Untouched)
}
