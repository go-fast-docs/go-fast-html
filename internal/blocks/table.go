// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package blocks

import (
	"slices"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/clean"
	"github.com/go-fast-docs/go-fast-core/loss"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
)

const (
	maxColSpan = 1000  // as the HTML standard clamps colspan
	maxRowSpan = 65534 // and rowspan
)

// tableRow is a row of a table: its cells are those of gathered.cells
// from first up to last. The rows read wait for the end of the table, so
// a row and a cell hold no more than a few words each.
type tableRow struct {
	tr          *dom.Node
	first, last int32
	header      bool // in a thead
}

type placed struct {
	row, col, rs, cs int32
	text             string
	href             string
	hidden           gofastcore.Display // declared display reasons
}

// gathered is what gather collects of a table.
type gathered struct {
	rows  []tableRow
	cells []*dom.Node // of the rows, in their order
	// captions are the caption elements.
	captions []*dom.Node
	// beside holds, for a cell or a caption, what stands beside it in the
	// tree that is its content: an element at Extractor.MaxDepth keeps
	// nothing inside, and what it holds follows it (dom.Parse).
	beside map[*dom.Node][]*dom.Node
	// other are the elements inside the table that are not rows, cells
	// or captions (scripts, templates, hidden inputs), read after it.
	other []*dom.Node
	// last is the caption or cell content beside it goes with, nil when
	// none was met since what is not table structure.
	last *dom.Node
}

// gather collects the rows of a table, its captions and the elements
// inside it that are not rows or cells (scripts, templates, hidden
// inputs), which are read after it. Text never stands among a table's
// rows and cells in a tree the parser builds (it is put before the
// table) but where an element at the depth limit placed its content
// beside it: such text, and with it the elements beside a cell or a
// caption at the limit, are the content of the cell or caption before
// them (or, with none, read after the table), and a cell beside a row at
// the limit is a cell of that row. None of the text is left out.
func (w *walker) gather(n *dom.Node, header bool, g *gathered) {
	for c := n.FirstChild; c != nil; c = c.Next {
		switch {
		case c.Type == dom.CommentNode:
			g.other = append(g.other, c)
			continue
		case c.Type == dom.TextNode:
			if !isBlank(c.Text) {
				g.besideLast(c)
			}
			continue
		case c.Type != dom.ElementNode:
			continue
		case c.NS != dom.HTML:
			g.besideAtLimit(w, c)
			continue
		}
		switch c.Name {
		case "caption":
			g.captions = append(g.captions, c)
			g.last = c
		case "thead":
			w.gather(c, true, g)
		case "tbody", "tfoot", "form":
			w.gather(c, header, g)
		case "tr":
			g.rows = append(twice(g.rows), tableRow{tr: c, first: int32(len(g.cells)), last: int32(len(g.cells)), header: header})
			g.last = nil
			for d := c.FirstChild; d != nil; d = d.Next {
				switch {
				case d.Type == dom.ElementNode && d.NS == dom.HTML && (d.Name == "td" || d.Name == "th"):
					g.cell(d, header)
				case d.Type == dom.TextNode:
					if !isBlank(d.Text) {
						g.besideLast(d)
					}
				case d.Type == dom.CommentNode:
					g.other = append(g.other, d)
				default:
					g.besideAtLimit(w, d)
				}
			}
		case "td", "th":
			// Beside a row at the limit: a cell of that row.
			g.cell(c, header)
		case "col", "colgroup":
		default:
			g.besideAtLimit(w, c)
		}
	}
}

// cell adds td to the last row, or to a row of its own when there is
// none.
func (g *gathered) cell(td *dom.Node, header bool) {
	if len(g.rows) == 0 {
		g.rows = append(g.rows, tableRow{header: header})
	}
	g.cells = append(twice(g.cells), td)
	g.rows[len(g.rows)-1].last = int32(len(g.cells))
	g.last = td
}

// twice returns s with room for one more, doubled where it has none: the
// slices of a large table are then copied, and held twice, no more often
// than they have to be.
func twice[S ~[]E, E any](s S) S {
	if len(s) < cap(s) {
		return s
	}
	return slices.Grow(s, max(len(s), 4))
}

// of returns the cells of row r.
func (g *gathered) of(r tableRow) []*dom.Node { return g.cells[r.first:r.last] }

// besideLast makes x content of the last cell or caption; with none it is
// read after the table.
func (g *gathered) besideLast(x *dom.Node) {
	if g.last == nil {
		g.other = append(g.other, x)
		return
	}
	if g.beside == nil {
		g.beside = map[*dom.Node][]*dom.Node{}
	}
	g.beside[g.last] = append(g.beside[g.last], x)
}

// besideAtLimit makes x, an element among a table's rows or cells, the
// content of the cell or caption before it when that is at the depth
// limit; else x is read after the table.
func (g *gathered) besideAtLimit(w *walker, x *dom.Node) {
	if g.last != nil && w.atLimit(g.last) {
		g.besideLast(x)
		return
	}
	g.other = append(g.other, x)
}

// atLimit reports an element at the depth limit, which the parser keeps
// empty, its content placed after it (dom.Parse).
func (w *walker) atLimit(n *dom.Node) bool {
	return w.frameDepth+n.Depth() >= w.maxDepth()
}

func (w *walker) table(n *dom.Node) {
	var g gathered
	w.gather(n, false, &g)
	rows, other := g.rows, g.other
	if w.cell > 0 {
		w.flatTable(&g)
		return
	}
	w.hardFlush()
	for _, c := range g.captions {
		if len(g.beside[c]) == 0 {
			w.element(c)
			continue
		}
		// As element reads a caption, with its content beside it.
		w.softFlush()
		w.caption++
		w.own(c)
		w.children(c)
		for _, x := range g.beside[c] {
			w.node(x)
		}
		w.softFlush()
		w.caption--
	}
	w.hardFlush()

	if w.stop {
		return
	}

	// Place the cells on the grid. The table is a block, and each cell
	// of its grid takes room, filled or not: the room is taken row by
	// row as the rows are read (loss.RowFit; a table read whole has
	// taken BlockCost, RowCost for each row and CellCost for each cell
	// of its grid), and the cells' text as it is read, with DetailCost
	// for a cell that has an entry in Table.Cells, its link. Where the
	// text budget has no room for a row, or for the text of one of its
	// cells, that row is left out, whole, the table is given with the
	// rows before it, and the walk ends there.
	fit := loss.RowFit{Budget: w.cfg.Budget}
	// No more cells are placed than are read, or than there is room for.
	cells := make([]placed, 0, min(int64(len(g.cells)), w.cfg.Budget.Left()/gofastcore.CellCost+1))
	var busy []int // per column, the row up to which it is covered
	// kept is the rows the table has and width their columns; unfit
	// counts the rows read before any cell made a column, whose room is
	// taken with the first row that has one (a table with no cell is no
	// block and takes nothing).
	kept, width, unfit, cut := len(rows), 0, 0, false
	for r, row := range rows {
		c := 0
		nCells := len(cells)
		var cleaned clean.Counts // of the row's cells, counted when it is kept
		for _, td := range g.of(row) {
			for c < len(busy) && busy[c] > r {
				c++
			}
			cs := spanAttr(td, "colspan", 1, maxColSpan)
			rs := spanAttr(td, "rowspan", 0, maxRowSpan)
			if rs == 0 || rs > len(rows)-r {
				rs = len(rows) - r
			}
			// A grid wider than the budget can hold with this row is
			// cut here, before the columns are made (spans make it
			// cheap): what RowFit.Add would find at the end of the row.
			if need := gofastcore.BlockCost + int64(r+1)*(gofastcore.RowCost+gofastcore.CellCost*int64(max(c+cs, len(busy)))) - fit.Taken; need > w.cfg.Budget.Left() {
				w.cfg.Budget.Exhaust()
				cut = true
				break
			}
			for len(busy) < c+cs {
				busy = append(busy, 0)
			}
			for k := c; k < c+cs; k++ {
				busy[k] = r + rs
			}
			text, hidden, href, n := w.cellText(td, g.beside[td])
			if w.stop && !w.cfg.Budget.Spent() {
				return // the walk was stopped (the context), not cut
			}
			// The budget ended in the cell (a script in it, kept in
			// the stored part), or with its text.
			cost := len(text) + len(href)
			if href != "" {
				cost += gofastcore.DetailCost
			}
			if w.stop || !w.cfg.Budget.Take(cost) {
				cut = true
				break
			}
			cleaned.Add(n)
			cells = append(cells, placed{int32(r), int32(c), int32(rs), int32(cs), text, href, hidden})
			c += cs
		}
		if !cut {
			if len(busy) == 0 {
				unfit++
				continue
			}
			for ; unfit > 0 && !cut; unfit-- {
				cut = !fit.Add(0, 0)
			}
			cut = cut || !fit.Add(len(busy), int(row.last-row.first))
		}
		if cut {
			kept, cells = r, cells[:nCells]
			break
		}
		w.count(cleaned)
		width = len(busy)
	}
	if cut {
		w.res.Cut, w.stop = true, true
		if kept > 0 && width > 0 {
			w.res.Tables.Cut(kept)
			w.emitTable(n, &g, rows[:kept], cells, width, true)
		}
		return
	}
	if width > 0 {
		w.emitTable(n, &g, rows, cells, width, false)
	}
	for _, o := range other {
		w.node(o)
	}
	w.flush()
}

// spanAttr reads colspan or rowspan, clamped as the standard does.
func spanAttr(n *dom.Node, name string, lo, hi int) int {
	v, ok := n.Attr(name)
	if !ok {
		return 1
	}
	x, ok := parseInt(v)
	if !ok || x < int64(lo) {
		return 1
	}
	return int(min(x, int64(hi)))
}

// cellText reads a cell's text, with what stands beside it that is its
// content (gathered.beside): block boundaries in it are line breaks.
func (w *walker) cellText(td *dom.Node, beside []*dom.Node) (text string, hidden gofastcore.Display, href string, cleaned clean.Counts) {
	saved := w.buf
	w.buf, w.cellBuf = w.cellBuf, nil
	if w.buf == nil {
		w.buf = newBuf()
	}
	w.cell++
	w.children(td)
	for _, x := range beside {
		w.node(x)
	}
	w.cell--
	text, hidden, _ = w.buf.finish()
	href, cleaned = w.buf.href, w.buf.takeCounts()
	if !w.stop && w.buf.again() {
		w.cellBuf = w.buf // for the next cell
	}
	w.buf = saved
	if !w.cfg.Spans {
		href = ""
	}
	return text, hidden, href, cleaned
}

// emitTable makes the block of table n from rows and the cells placed
// on them, width columns wide. cut says that the text budget ended in
// the table and rows are those before the row it ended in: the block's
// location is then the element as far as the last of them, the bytes
// that were read into it.
func (w *walker) emitTable(n *dom.Node, g *gathered, rows []tableRow, cells []placed, width int, cut bool) {
	fit := len(rows)
	grid := make([][]string, fit)
	for i := range grid {
		grid[i] = make([]string, width)
	}
	t := &gofastcore.Table{Rows: grid}
	// Each row's place: its tr element's bytes and id.
	var placedRows bool
	locs := make([]gofastcore.Location, fit)
	for i := range locs {
		if tr := rows[i].tr; tr != nil {
			l := w.loc(tr.Start, g.rowEnd(rows[i]), w.anchorOf(tr))
			if l.Length == 0 {
				l.Offset = 0 // no bytes of its own (a row of a srcdoc frame)
			}
			locs[i] = l
			placedRows = placedRows || l != (gofastcore.Location{})
		}
	}
	if placedRows {
		t.RowLocs = locs
	}
	for t.HeaderRows < fit && g.headerRow(rows[t.HeaderRows]) {
		t.HeaderRows++
	}
	whole, any, seen := gofastcore.DisplayAny, n.Display, false
	merges, details := 0, 0
	for _, p := range cells {
		if int(p.row) >= fit {
			continue
		}
		if p.rs > 1 || p.cs > 1 {
			merges++
		}
		if p.href != "" {
			details++
		}
		if p.text == "" {
			continue
		}
		whole &= p.hidden
		any |= p.hidden
		seen = true
	}
	if !seen {
		whole = n.Display
	}
	// As long as they will be, where there are any: grown one by one,
	// they were held twice over.
	if merges > 0 {
		t.Merges = make([]gofastcore.Merge, 0, merges)
	}
	if details > 0 {
		t.Cells = make([]gofastcore.CellDetail, 0, details)
	}
	for _, p := range cells {
		if int(p.row) >= fit {
			continue
		}
		row, col, cs := int(p.row), int(p.col), int(p.cs)
		grid[row][col] = p.text
		rs := min(int(p.rs), fit-row)
		if rs > 1 || cs > 1 {
			t.Merges = append(t.Merges, gofastcore.Merge{Row: row, Col: col, RowSpan: rs, ColSpan: cs})
		}
		if p.href != "" {
			t.Cells = append(t.Cells, gofastcore.CellDetail{Row: row, Col: col, Href: p.href})
		}
		if part := p.hidden &^ whole; part != 0 && p.text != "" {
			t.Display = append(t.Display, gofastcore.DisplayCells{Row: row, Col: col, RowSpan: rs, ColSpan: cs, Display: part})
		}
	}
	end := n.End
	if cut {
		if e := g.rowEnd(rows[fit-1]); e > n.Start {
			end = e
		}
	}
	w.res.Blocks = append(w.res.Blocks, gofastcore.Block{Kind: gofastcore.KindTable, Table: t, Display: any,
		Loc: w.loc(n.Start, end, w.anchorOf(n))})
}

// rowEnd is where the row r ends in the page: the end of its tr
// element, or of its last cell for a row the parser implied (no tag of
// its own, and its end is the table's; it is its cells) and for cells
// that stand in no row. It is 0 for a row with neither.
func (g *gathered) rowEnd(r tableRow) int {
	c := g.of(r)
	switch {
	case r.tr == nil && len(c) > 0:
		return c[len(c)-1].End
	case r.tr == nil:
		return 0
	case len(c) > 0 && r.tr.Start == c[0].Start:
		return c[len(c)-1].End
	}
	return r.tr.End
}

// headerRow reports a row of a thead, or one whose cells are all th.
func (g *gathered) headerRow(r tableRow) bool {
	if r.header {
		return true
	}
	if r.first == r.last {
		return false
	}
	for _, c := range g.of(r) {
		if c.Name != "th" {
			return false
		}
	}
	return true
}

// flatTable writes a table inside a table cell into the cell's text: a
// line for each row, its cells separated by spaces.
func (w *walker) flatTable(g *gathered) {
	w.buf.softBreak()
	for _, c := range g.captions {
		w.children(c)
		for _, x := range g.beside[c] {
			w.node(x)
		}
		w.buf.softBreak()
	}
	for _, r := range g.rows {
		for _, td := range g.of(r) {
			w.buf.space()
			w.children(td)
			for _, x := range g.beside[td] {
				w.node(x)
			}
			w.buf.space()
		}
		w.buf.softBreak()
	}
	for _, o := range g.other {
		w.node(o)
	}
}
