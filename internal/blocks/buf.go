// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package blocks

import (
	"slices"
	"sync"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/blocktext"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/loss"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
)

// buf collects the text of one block, with core's blocktext.Builder: it
// collapses white space as CSS asks, keeps the spans of inline elements
// true through line breaks, cleans the text and places display reasons.
type buf struct {
	t blocktext.Builder
	// start and end are the block's range in the decoded input; start is
	// -1 while nothing has been added.
	start, end int
	// first is the offset of the block's first text that is not white
	// space, -1 while there is none.
	first  int
	anchor string
	href   string // the first link, for a table cell
	// anchors are the anchor spans open, each with its number (serial
	// counts them): an anchor marks where its element's text begins, so
	// its span ends with the first block that has some of that text,
	// where a style goes on into the next (closeAnchors); that of an
	// element with no text waits for the text that follows it.
	anchors []anchorSpan
	serial  int
	// style is the style the elements around what is added give it,
	// whose spans are open (walker.inline): an element nested in them
	// that adds no style of its own opens none.
	style gofastcore.Style
	// taken is what takeCounts has given of the builder's counts.
	taken clean.Counts
}

func newBuf() *buf {
	b := bufPool.Get().(*buf)
	b.start, b.first = -1, -1
	return b
}

// bufPool holds buffers, with their room for text, for reuse from one
// document to the next.
var bufPool = sync.Pool{New: func() any { return &buf{} }}

// maxBufKept is the most room for text, in bytes, that a buffer given back
// to bufPool has.
const maxBufKept = 64 << 10

// release gives the buffer back for the next document, as new: it must not
// be used after.
func (b *buf) release() {
	if cap(b.t.Text()) > maxBufKept {
		return
	}
	b.t.Reset()
	b.t.Flags, b.t.Removed, b.t.Mapped, b.t.Replaced = 0, 0, 0, 0
	b.t.KeepIndent, b.t.KeepTrailing, b.t.KeepStated = false, false, false
	*b = buf{t: b.t}
	bufPool.Put(b)
}

// reset readies the buffer for the next block, after finish. Inline
// elements still open stay open in the builder.
func (b *buf) reset() {
	b.start, b.end, b.first = -1, 0, -1
	b.anchor, b.href = "", ""
}

// again readies the buffer of a table's cell, after finish, for the next
// one, and reports whether it can be used: not where an anchor in the
// cell still waits for text.
func (b *buf) again() bool {
	if len(b.anchors) > 0 {
		return false
	}
	b.reset()
	b.style, b.serial = 0, 0
	b.t.KeepIndent, b.t.KeepTrailing = false, false
	return true
}

// cover widens the block's source range to [start, end).
func (b *buf) cover(start, end int) {
	if b.start < 0 || start < b.start {
		b.start = start
	}
	if end > b.end {
		b.end = end
	}
}

// empty reports whether no text has been written to the block: only
// white space, or nothing.
func (b *buf) empty() bool { return b.t.Empty() }

// space adds collapsed white space between what came before and what
// follows.
func (b *buf) space() { b.t.Space() }

// lineBreak ends the line: white space before it is dropped.
// lineBreak adds a line break; one the page declares not displayed (a
// <br> in a hidden element) is in a span with those reasons, so that
// taking it out leaves the white space shown before it.
func (b *buf) lineBreak(h gofastcore.Display) {
	if h == 0 {
		b.t.LineBreak()
		return
	}
	s := b.t.Open(gofastcore.Span{Display: h})
	b.t.LineBreak()
	b.t.Close(s)
}

// softBreak separates what follows from what came before, as a block
// boundary does inside a list item or table cell.
func (b *buf) softBreak() { b.t.LineEnd() }

// add appends text in the given white-space mode with its declared
// display reasons. Verbatim text (declared code) keeps every character but
// control characters, and has a code point from U+0080 to U+009F read as
// the windows-1252 character of its value, as all text has; other text has its white space collapsed per mode and its
// ligatures written as letters.
func (b *buf) add(t string, ws dom.WS, h gofastcore.Display, verbatim bool) {
	mode := blocktext.Collapse
	switch ws {
	case dom.Pre:
		mode = blocktext.Keep
	case dom.PreLine:
		mode = blocktext.KeepLineEnds
	}
	b.t.Flags = clean.Ligatures
	if verbatim {
		mode, b.t.Flags = blocktext.Keep, clean.Verbatim
		b.t.KeepIndent, b.t.KeepTrailing = true, true
	}
	if h != 0 {
		s := b.t.Open(gofastcore.Span{Display: h})
		b.t.AppendString(t, mode)
		b.t.Close(s)
	} else {
		b.t.AppendString(t, mode)
	}
}

// takeCounts returns what cleaning did to the text added since the last
// call (clean.Counts): the control characters with no meaning as text
// it removed, not white space, line ends or tabs, and the code points
// from U+0080 to U+009F it read as windows-1252 characters or replaced.
// The caller counts it where the text is given (walker.count).
func (b *buf) takeCounts() clean.Counts {
	n := loss.Since(&b.t, b.taken)
	b.taken = loss.Built(&b.t)
	return n
}

// finish returns the block's text, trimmed, with its display reasons and
// spans.
func (b *buf) finish() (text string, display gofastcore.Display, spans []gofastcore.Span) {
	b.closeAnchors()
	text, spans, display = b.t.Finish()
	return text, display, spans
}

type anchorSpan struct {
	h blocktext.Span
	n int
}

// MaxOpenAnchors bounds the anchor spans open, or waiting for text, at
// once; past it an anchor is left out.
const MaxOpenAnchors = 64

// openAnchor opens an anchor span, and returns its number for
// closeAnchor; 0 when MaxOpenAnchors are open.
func (b *buf) openAnchor(id string) int {
	if len(b.anchors) >= MaxOpenAnchors {
		return 0
	}
	b.serial++
	b.anchors = append(b.anchors, anchorSpan{b.t.Open(gofastcore.Span{Anchor: id}), b.serial})
	return b.serial
}

// closeAnchor closes the anchor span numbered n at the end of its
// element, unless the end of a block closed it; one that covers no text
// yet stays open, for the text that follows.
func (b *buf) closeAnchor(n int) {
	for k, v := range slices.Backward(b.anchors) {
		if v.n == n {
			if len(b.t.OpenText(v.h)) == 0 {
				return
			}
			b.t.Close(v.h)
			b.anchors = append(b.anchors[:k], b.anchors[k+1:]...)
			return
		}
	}
}

// closeAnchors closes, at the end of a block, the anchor spans that
// cover some of its text; the others go on to the next block.
func (b *buf) closeAnchors() {
	kept := b.anchors[:0]
	for _, a := range b.anchors {
		if len(b.t.OpenText(a.h)) > 0 {
			b.t.Close(a.h)
		} else {
			kept = append(kept, a)
		}
	}
	b.anchors = kept
}

// isBlank reports text of nothing but HTML's white space (space, tab, line
// feed, carriage return, form feed).
func isBlank(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c != ' ' && c != '\n' && c != '\t' && c != '\r' && c != '\f' {
			return false
		}
	}
	return true
}
