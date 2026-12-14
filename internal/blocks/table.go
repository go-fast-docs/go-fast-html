package blocks

import (
	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
	"github.com/go-fast-docs/go-fast-html/internal/warn"
)

const (
	maxColSpan = 1000  // as the HTML standard clamps colspan
	maxRowSpan = 65534 // and rowspan
)

type tableRow struct {
	tr     *dom.Node
	cells  []*dom.Node
	header bool // in a thead
	// beside holds, for each cell, what stands beside it in the tree
	// that is its content: an element at Extractor.MaxDepth keeps
	// nothing inside, and what it holds follows it (dom.Parse).
	beside [][]*dom.Node
}

type placed struct {
	row, col, rs, cs int
	text             string
	hidden           gofastcore.Display // declared display reasons
	href             string
}

// gathered is what gather collects of a table.
type gathered struct {
	rows []tableRow
	// captions are the caption elements, and captionBeside what stands
	// beside each that is its content (tableRow.beside).
	captions      []*dom.Node
	captionBeside [][]*dom.Node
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
			g.captionBeside = append(g.captionBeside, nil)
			g.last = c
		case "thead":
			w.gather(c, true, g)
		case "tbody", "tfoot", "form":
			w.gather(c, header, g)
		case "tr":
			g.rows = append(g.rows, tableRow{tr: c, header: header})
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
	r := &g.rows[len(g.rows)-1]
	r.cells = append(r.cells, td)
	r.beside = append(r.beside, nil)
	g.last = td
}

// besideLast makes x content of the last cell or caption; with none it is
// read after the table.
func (g *gathered) besideLast(x *dom.Node) {
	switch {
	case g.last == nil:
		g.other = append(g.other, x)
	case g.last.Name == "caption":
		i := len(g.captionBeside) - 1
		g.captionBeside[i] = append(g.captionBeside[i], x)
	default:
		r := &g.rows[len(g.rows)-1]
		r.beside[len(r.beside)-1] = append(r.beside[len(r.beside)-1], x)
	}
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
	for i, c := range g.captions {
		if len(g.captionBeside[i]) == 0 {
			w.element(c)
			continue
		}
		// As element reads a caption, with its content beside it.
		w.softFlush()
		w.caption++
		w.own(c)
		w.children(c)
		for _, x := range g.captionBeside[i] {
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
	// row as the rows are read (warn.RowFit; a table read whole has
	// taken BlockCost and CellCost for each cell of its grid), and the
	// cells' text as it is read. Where the text budget has no room for
	// a row, or for the text of one of its cells, that row is left out,
	// whole, the table is given with the rows before it, and the walk
	// ends there.
	fit := warn.RowFit{Budget: w.cfg.Budget}
	var cells []placed
	var busy []int // per column, the row up to which it is covered
	// kept is the rows the table has and width their columns; unfit
	// counts the rows read before any cell made a column, whose room is
	// taken with the first row that has one (a table with no cell is no
	// block and takes nothing).
	kept, width, unfit, cut := len(rows), 0, 0, false
	for r, row := range rows {
		c := 0
		nCells := len(cells)
		for j, td := range row.cells {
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
			if need := gofastcore.BlockCost + gofastcore.CellCost*int64(r+1)*int64(max(c+cs, len(busy))) - fit.Taken; need > w.cfg.Budget.Left() {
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
			text, hidden, href := w.cellText(td, row.beside[j])
			if w.stop && !w.cfg.Budget.Spent() {
				return // the walk was stopped (the context), not cut
			}
			// The budget ended in the cell (a script in it, kept in
			// the stored part), or with its text.
			if w.stop || !w.cfg.Budget.Take(len(text)+len(href)) {
				cut = true
				break
			}
			cells = append(cells, placed{r, c, rs, cs, text, hidden, href})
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
			cut = cut || !fit.Add(len(busy), len(row.cells))
		}
		if cut {
			kept, cells = r, cells[:nCells]
			break
		}
		width = len(busy)
	}
	if cut {
		w.res.Cut, w.stop = true, true
		if kept > 0 && width > 0 {
			w.res.Tables.Cut(kept)
			w.emitTable(n, rows[:kept], cells, width, true)
		}
		return
	}
	if width > 0 {
		w.emitTable(n, rows, cells, width, false)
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
// content (tableRow.beside): block boundaries in it are line breaks.
func (w *walker) cellText(td *dom.Node, beside []*dom.Node) (string, gofastcore.Display, string) {
	saved := w.buf
	w.buf = w.newBuf()
	w.cell++
	w.children(td)
	for _, x := range beside {
		w.node(x)
	}
	w.cell--
	text, hidden, _ := w.buf.finish()
	href := w.buf.href
	w.buf = saved
	if !w.cfg.Spans {
		href = ""
	}
	return text, hidden, href
}

// emitTable makes the block of table n from rows and the cells placed
// on them, width columns wide. cut says that the text budget ended in
// the table and rows are those before the row it ended in: the block's
// location is then the element as far as the last of them, the bytes
// that were read into it.
func (w *walker) emitTable(n *dom.Node, rows []tableRow, cells []placed, width int, cut bool) {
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
			l := w.loc(tr.Start, rowEnd(rows[i]), w.anchorOf(tr))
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
	for t.HeaderRows < fit && headerRow(rows[t.HeaderRows]) {
		t.HeaderRows++
	}
	whole, any, seen := gofastcore.DisplayAny, n.Display, false
	for _, p := range cells {
		if p.row >= fit || p.text == "" {
			continue
		}
		whole &= p.hidden
		any |= p.hidden
		seen = true
	}
	if !seen {
		whole = n.Display
	}
	for _, p := range cells {
		if p.row >= fit {
			continue
		}
		grid[p.row][p.col] = p.text
		rs := min(p.rs, fit-p.row)
		if rs > 1 || p.cs > 1 {
			t.Merges = append(t.Merges, gofastcore.Merge{Row: p.row, Col: p.col, RowSpan: rs, ColSpan: p.cs})
		}
		if p.href != "" {
			t.Cells = append(t.Cells, gofastcore.CellDetail{Row: p.row, Col: p.col, Href: p.href})
		}
		if part := p.hidden &^ whole; part != 0 && p.text != "" {
			t.Display = append(t.Display, gofastcore.DisplayCells{Row: p.row, Col: p.col, RowSpan: rs, ColSpan: p.cs, Display: part})
		}
	}
	end := n.End
	if cut {
		if e := rowEnd(rows[fit-1]); e > n.Start {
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
func rowEnd(r tableRow) int {
	c := r.cells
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
func headerRow(r tableRow) bool {
	if r.header {
		return true
	}
	if len(r.cells) == 0 {
		return false
	}
	for _, c := range r.cells {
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
	for i, c := range g.captions {
		w.children(c)
		for _, x := range g.captionBeside[i] {
			w.node(x)
		}
		w.buf.softBreak()
	}
	for _, r := range g.rows {
		for j, td := range r.cells {
			w.buf.space()
			w.children(td)
			for _, x := range r.beside[j] {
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
