// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package dom

import (
	"github.com/go-fast-docs/go-fast-core"
)

// room counts what the rows of a page's tables will take of the text
// budget while the tree is built, so that the tree ends where the budget
// does: a row of one empty cell is ten bytes of a page and three nodes,
// 384 bytes, and a tree of every row of a table the budget holds the
// first rows of held many times the text limit. What is counted is never
// more than the walk takes (package blocks' table): the rows and cells
// of a table that stands in no other and in nothing that is read in a
// way of its own, the text of a cell that is letters and digits, and the
// detail of one that is a link. So the walk of a tree that ends here
// ends before it, at the row it would have ended at in the whole tree.
type room struct {
	// left is what is left of the budget, and on says that it is counted.
	left int64
	on   bool
	// links counts the detail of a cell that is a link.
	links bool
	// table is the table whose rows are counted; rows are those read
	// before its first cell, which takes their room (a table with no
	// cell is no block and takes nothing), and cells says it was read.
	table *Node
	rows  int64
	cells bool
}

// mostRoom is the most a byte of a page can take of the text budget in
// the rows counted here: a row, RowCost and CellCost and the block's, is
// written in no fewer than four bytes. A page shorter than the room
// divided by this is read without counting.
const mostRoom = (gofastcore.BlockCost + gofastcore.RowCost + gofastcore.CellCost) / 4

func newRoom(opt Options, page int) room {
	if opt.Room == nil || int64(page) <= *opt.Room/mostRoom {
		return room{}
	}
	return room{left: *opt.Room, on: true, links: opt.Links}
}

// around are the elements a table can stand in and be read as a table,
// each read in its place: see blocks' element.
var around = set("html", "body", "div", "center", "main", "section", "article", "header", "footer",
	"aside", "nav", "form", "fieldset", "figure", "blockquote", "ul", "ol", "menu", "dir", "li", "dl", "dd", "dt",
	"details", "span", "font", "a", "b", "big", "em", "i", "s", "small", "strong", "u")

// counted reports whether the rows of table n, the last of the open
// elements, can be counted.
func (b *builder) counted(n *Node) bool {
	if b.limited || n.depth+4 > b.maxDepth || len(b.stack)+4 > b.maxStack {
		return false
	}
	for i := 1; i < len(b.stack); i++ {
		e := b.stack[i].node
		if e.NS != HTML || e != n && !around[e.Name] {
			return false
		}
		for _, a := range e.Attrs {
			// A note or a page break, whose text is read apart.
			if a.Name == "role" || a.Name == "epub:type" {
				return false
			}
		}
	}
	return true
}

// rowsIn reports whether n holds rows of the table counted: the table,
// or a part of it.
func (r *room) rowsIn(n *Node) bool {
	if n == nil || r.table == nil {
		return false
	}
	return n == r.table || n.Parent == r.table && n.NS == HTML && (n.Name == "tbody" || n.Name == "thead" || n.Name == "tfoot")
}

// between reports whether n is the table counted, a part of it or a row of
// it, where white space is between cells and rows. (In a table that is
// read another way, as in a pre, white space can be text.)
func (r *room) between(n *Node) bool {
	return r.rowsIn(n) || n.NS == HTML && n.Name == "tr" && r.rowsIn(n.Parent)
}

// put counts n, an element put in the tree and left open.
func (b *builder) put(n *Node) {
	r := &b.room
	switch n.Name {
	case "table":
		if b.counted(n) {
			r.table, r.rows, r.cells = n, 0, false
		}
	case "tr":
		switch {
		case !r.rowsIn(n.Parent):
		case r.cells:
			r.left -= gofastcore.RowCost
		default:
			r.rows++
		}
	case "td", "th":
		if tr := n.Parent; tr == nil || tr.NS != HTML || tr.Name != "tr" || !r.rowsIn(tr.Parent) {
			return
		}
		if !r.cells {
			r.cells = true
			r.left -= gofastcore.BlockCost + r.rows*gofastcore.RowCost
		}
		r.left -= gofastcore.CellCost
	}
}

// closed counts what is in a cell n that ends: its text and its link,
// where it holds nothing but one text, or one link with one text.
func (b *builder) closed(n *Node) {
	if n.Name != "td" && n.Name != "th" || n.Parent == nil || !b.room.rowsIn(n.Parent.Parent) || n.FirstChild != n.LastChild || n.FirstChild == nil {
		return
	}
	c := n.FirstChild
	if c.Type == ElementNode && c.NS == HTML && c.Name == "a" && c.FirstChild == c.LastChild {
		if b.room.links && len(c.Attrs) == 1 && c.Attrs[0].Name == "href" && plainBytes(c.Attrs[0].Value) > 0 {
			b.room.left -= gofastcore.DetailCost + 1
		}
		c = c.FirstChild
	}
	if c != nil && c.Type == TextNode {
		b.room.left -= plainBytes(c.Text)
	}
}

// plainBytes counts the ASCII letters and digits of s, which cleaning
// keeps.
func plainBytes(s string) int64 {
	n := int64(0)
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z' {
			n++
		}
	}
	return n
}
