// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"fmt"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/loss"
)

// cutRows is a table's rows in HTML: n rows of three cells.
func cutRows(n int) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, "<tr><td>r%d alpha</td><td>beta %d</td><td>gamma</td></tr>", i, i)
	}
	return b.String()
}

// cutRowCost is what row i of cutRows takes from the text budget: the
// row, its three cells and their text.
func cutRowCost(i int) int {
	return gofastcore.RowCost + 3*gofastcore.CellCost + len(fmt.Sprintf("r%d alphabeta %dgamma", i, i))
}

// cutRowsFit is how many rows of cutRows a budget of limit holds after
// before bytes: the block, then each row whole.
func cutRowsFit(limit, before, n int) int {
	left := limit - before - gofastcore.BlockCost
	for i := 1; i <= n; i++ {
		if left -= cutRowCost(i); left < 0 {
			return i - 1
		}
	}
	return n
}

// textLimit is the options with the limit on text alone.
func textLimit(n int64) *gofastcore.Options {
	return &gofastcore.Options{Limits: gofastcore.Limits{MaxTextBytes: n}}
}

// cutWarning is the limit.exceeded messages of the part.
func cutWarning(p gofastcore.Part) string {
	return strings.Join(warningsOf(p, gofastcore.WarnLimitExceeded), " | ")
}

const cutHead = "the limit on text (Limits.MaxTextBytes) was reached; "

// A table the text limit ends in keeps the rows read whole before the
// row it ended in, as one block, and the warning says after which row,
// in the words of go-fast-ooxml, go-fast-msbin and go-fast-xml. (The
// table was left out whole when the text of its cells did not fit, and
// the warning named no table.)
func TestTableCutKeepsRows(t *testing.T) {
	const rows = 40
	src := "<p>before</p><table>" + cutRows(rows) + "</table><p>after</p>"
	before := gofastcore.BlockCost + len("before")
	for _, limit := range []int{700, 1000, 1500, 2600} {
		want := cutRowsFit(limit, before, rows)
		if want == 0 || want == rows {
			t.Fatalf("limit %d: the case keeps %d rows", limit, want)
		}
		doc := extract(t, src, textLimit(int64(limit)))
		p := doc.Parts[0]
		if len(p.Blocks) != 2 || p.Blocks[1].Table == nil {
			t.Fatalf("limit %d: blocks %s", limit, show(doc))
		}
		tb := p.Blocks[1].Table
		if len(tb.Rows) != want || len(tb.RowLocs) != want {
			t.Fatalf("limit %d: %d rows, %d row locations, want %d", limit, len(tb.Rows), len(tb.RowLocs), want)
		}
		if last := strings.Join(tb.Rows[want-1], "|"); last != fmt.Sprintf("r%d alpha|beta %d|gamma", want, want) {
			t.Errorf("limit %d: last row %q", limit, last)
		}
		if got, w := cutWarning(p), fmt.Sprintf("%sthe table is cut off after its row %d; the body is cut off there", cutHead, want); got != w {
			t.Errorf("limit %d:\n got %s\nwant %s", limit, got, w)
		}
		// The block is the element as far as the last row kept.
		end := strings.Index(src, fmt.Sprintf("<tr><td>r%d alpha", want+1))
		if l := p.Blocks[1].Loc; l.Offset != int64(strings.Index(src, "<table>")) || l.Offset+l.Length != int64(end) {
			t.Errorf("limit %d: table at %d+%d, want its start to %d", limit, l.Offset, l.Length, end)
		}
	}
}

// A table read whole has taken BlockCost, CellCost for each cell of its
// grid and its text: with one byte less, its last row is left out.
func TestTableCutAtTheByte(t *testing.T) {
	const rows = 12
	src := "<table>" + cutRows(rows) + "</table>"
	whole := gofastcore.BlockCost
	for i := 1; i <= rows; i++ {
		whole += cutRowCost(i)
	}
	doc := extract(t, src, textLimit(int64(whole)))
	if p := doc.Parts[0]; len(p.Blocks) != 1 || len(p.Blocks[0].Table.Rows) != rows || len(p.Warnings) != 0 {
		t.Fatalf("at %d bytes: %s %+v", whole, show(doc), p.Warnings)
	}
	doc = extract(t, src, textLimit(int64(whole-1)))
	p := doc.Parts[0]
	if len(p.Blocks) != 1 || len(p.Blocks[0].Table.Rows) != rows-1 {
		t.Fatalf("at %d bytes: %s", whole-1, show(doc))
	}
	if got, w := cutWarning(p), fmt.Sprintf("%sthe table is cut off after its row %d; the body is cut off there", cutHead, rows-1); got != w {
		t.Errorf("got %s\nwant %s", got, w)
	}
}

// The row whose cell's text the budget cannot hold is left out whole:
// no cell of it is in the table.
func TestTableCutInACell(t *testing.T) {
	var b strings.Builder
	b.WriteString("<table>")
	for i := 1; i <= 10; i++ {
		long := "x"
		if i == 5 {
			long = strings.Repeat("w", 2000)
		}
		fmt.Fprintf(&b, "<tr><td>r%d</td><td>%s</td></tr>", i, long)
	}
	b.WriteString("</table><p>after</p>")
	doc := extract(t, b.String(), textLimit(1000))
	p := doc.Parts[0]
	if len(p.Blocks) != 1 || p.Blocks[0].Table == nil || len(p.Blocks[0].Table.Rows) != 4 {
		t.Fatalf("blocks %s", show(doc))
	}
	if r := p.Blocks[0].Table.Rows[3]; r[0] != "r4" || r[1] != "x" {
		t.Errorf("last row %q", r)
	}
	if got, w := cutWarning(p), cutHead+"the table is cut off after its row 4; the body is cut off there"; got != w {
		t.Errorf("got %s\nwant %s", got, w)
	}
}

// A table with no row before the one the budget ended in gives no block,
// and the warning names no table.
func TestTableCutNoRow(t *testing.T) {
	src := "<p>before</p><table><tr><td>" + strings.Repeat("w", 2000) + "</td></tr>" + cutRows(3) + "</table>"
	doc := extract(t, src, textLimit(1000))
	p := doc.Parts[0]
	if len(p.Blocks) != 1 || p.Blocks[0].Text != "before" {
		t.Fatalf("blocks %s", show(doc))
	}
	if got, w := cutWarning(p), cutHead+"the body is cut off there"; got != w {
		t.Errorf("got %s\nwant %s", got, w)
	}
}

// A table in a cell of another table is that cell's text: it is the
// outer table that is cut, before the row of that cell.
func TestTableCutNested(t *testing.T) {
	inner := "<table>" + cutRows(3) + "</table>"
	var b strings.Builder
	b.WriteString("<table>")
	for i := 1; i <= 20; i++ {
		fmt.Fprintf(&b, "<tr><td>o%d</td><td>%s</td></tr>", i, inner)
	}
	b.WriteString("</table>")
	doc := extract(t, b.String(), textLimit(1000))
	p := doc.Parts[0]
	if len(p.Blocks) != 1 || p.Blocks[0].Table == nil {
		t.Fatalf("blocks %s", show(doc))
	}
	tb := p.Blocks[0].Table
	n := len(tb.Rows)
	if n == 0 || n >= 20 || tb.Rows[n-1][0] != fmt.Sprintf("o%d", n) || !strings.Contains(tb.Rows[n-1][1], "r3 alpha beta 3 gamma") {
		t.Fatalf("%d rows, the last %q", n, tb.Rows[max(n-1, 0)])
	}
	if got, w := cutWarning(p), fmt.Sprintf("%sthe table is cut off after its row %d; the body is cut off there", cutHead, n); got != w {
		t.Errorf("got %s\nwant %s", got, w)
	}
}

// A cell that spans rows the table lost spans the rows it has, and a
// header row is counted with the block's rows.
func TestTableCutSpansAndHeader(t *testing.T) {
	src := "<table><thead><tr><th>A</th><th>B</th><th>C</th><th>D</th></tr></thead><tbody>" +
		strings.Replace(cutRows(30), "<tr>", "<tr><td rowspan=30>span</td>", 1) + "</tbody></table>"
	doc := extract(t, src, textLimit(1000))
	p := doc.Parts[0]
	if len(p.Blocks) != 1 || p.Blocks[0].Table == nil {
		t.Fatalf("blocks %s", show(doc))
	}
	tb := p.Blocks[0].Table
	n := len(tb.Rows)
	if n < 3 || n >= 31 || tb.HeaderRows != 1 || len(tb.Rows[0]) != 4 {
		t.Fatalf("%d rows, %d header rows", n, tb.HeaderRows)
	}
	if len(tb.Merges) != 1 || tb.Merges[0] != (gofastcore.Merge{Row: 1, Col: 0, RowSpan: n - 1, ColSpan: 1}) {
		t.Errorf("merges %+v with %d rows", tb.Merges, n)
	}
	if got, w := cutWarning(p), fmt.Sprintf("%sthe table is cut off after its row %d; the body is cut off there", cutHead, n); got != w {
		t.Errorf("got %s\nwant %s", got, w)
	}
}

// A table with no cell is no block and takes nothing from the budget.
func TestTableWithNoCellTakesNothing(t *testing.T) {
	src := "<table><tr></tr><tr></tr></table><p>x</p>"
	doc := extract(t, src, textLimit(int64(gofastcore.BlockCost+1)))
	p := doc.Parts[0]
	if len(p.Blocks) != 1 || p.Blocks[0].Text != "x" || len(p.Warnings) != 0 {
		t.Fatalf("blocks %s, warnings %+v", show(doc), p.Warnings)
	}
}

// The same holds wherever a table is read: in Markdown, in a chapter of
// an EPUB, in the page of an MHTML file and in a cell of a notebook,
// each with its own words for what is cut off; and for the table a CSV
// file is and the table of a run of records in JSON or YAML, which kept
// their rows and now name the last.
func TestTableCutEveryFormat(t *testing.T) {
	const rows = 40
	var md, csv strings.Builder
	md.WriteString("| a | b | c |\n|---|---|---|\n")
	for i := 1; i <= rows; i++ {
		fmt.Fprintf(&md, "| r%d alpha | beta %d | gamma |\n", i, i)
		fmt.Fprintf(&csv, "r%d alpha,beta %d,gamma\n", i, i)
	}
	records := make([]string, rows)
	yaml := ""
	for i := range records {
		records[i] = fmt.Sprintf(`{"a": "r%d alpha", "b": "beta %d"}`, i+1, i+1)
		yaml += fmt.Sprintf("- a: r%d alpha\n  b: beta %d\n", i+1, i+1)
	}
	table := "<table>" + cutRows(rows) + "</table>"
	mht := "From: <Saved by Blink>\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; type=\"text/html\"; boundary=B\r\n\r\n" +
		"--B\r\nContent-Type: text/html; charset=utf-8\r\nContent-Location: http://example.org/\r\n\r\n<html><body>" + table + "</body></html>\r\n--B--\r\n"
	cases := []struct {
		name string
		doc  *gofastcore.Document
		tail string
	}{
		{"markdown", extractAs(t, "md", md.String(), textLimit(1000)), "the body is cut off there"},
		{"epub", extractEPUB(t, chapterEPUB(t, []string{"c1.xhtml", xhtml("One", table)}, "", ""), textLimit(1000)), "the chapter is cut off there; the chapter's name was left out too"},
		{"mhtml", dataDoc(t, "page.mht", mht, textLimit(1000)), "the body is cut off there"},
		{"notebook", nbDoc(t, nb(mdCell("a", md.String()), mdCell("b", "after")), textLimit(1000)), "the body is cut off there (1 cell not read)"},
		{"csv", dataDoc(t, "t.csv", csv.String(), textLimit(1000)), "the sheet is cut off there (33 rows not read)"},
		{"json", dataDoc(t, "t.json", "["+strings.Join(records, ",\n")+"]", textLimit(1000)), "the body is cut off there (32 lines not read)"},
		{"yaml", dataDoc(t, "t.yaml", yaml, textLimit(1000)), "the body is cut off there (64 lines not read)"},
	}
	for _, c := range cases {
		var p *gofastcore.Part
		var tb *gofastcore.Table
		for i := range c.doc.Parts {
			for j := range c.doc.Parts[i].Blocks {
				if b := &c.doc.Parts[i].Blocks[j]; b.Table != nil {
					p, tb = &c.doc.Parts[i], b.Table
				}
			}
		}
		if tb == nil {
			t.Errorf("%s: no table: %s", c.name, show(c.doc))
			continue
		}
		n := len(tb.Rows)
		if n < 2 || n >= rows {
			t.Errorf("%s: %d rows", c.name, n)
		}
		got := cutWarning(*p)
		want := fmt.Sprintf("%sthe table is cut off after its row %d; ", cutHead, n)
		if got != want+c.tail {
			t.Errorf("%s:\n got %s\nwant %s%s", c.name, got, want, c.tail)
		}
	}
}

// The warning that the text budget cut a chapter off says of its name
// too when it names a table.
func TestNameLeftOutAfterATableCut(t *testing.T) {
	var cuts loss.TableCuts
	cuts.Cut(3)
	p := gofastcore.Part{Kind: gofastcore.PartChapter, Number: 1}
	p.Warn(gofastcore.SeverityError, gofastcore.WarnLimitExceeded, textCutMessage(p.Kind, cuts))
	nameLeftOut(&p, true)
	if want := cutHead + "the table is cut off after its row 3; the chapter is cut off there; the chapter's name was left out too"; len(p.Warnings) != 1 || p.Warnings[0].Message != want {
		t.Errorf("warnings %+v", p.Warnings)
	}
}
