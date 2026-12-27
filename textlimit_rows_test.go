// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"context"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
)

// rowsFormat writes a table of many rows in one of the formats.
type rowsFormat struct {
	name, format string
	// head is what comes before the rows, tail after them.
	head, tail string
	// cells is one row of n cells of text; "" where the format has no
	// such row.
	row func(n int, text string) string
	// first is a row with text, written before rows that have none: a
	// table with no text at all gives no block.
	first string
	// more is rows the document has beyond those written: a header row
	// made of the keys, the header.
	more int
	// decoded sets the decode limit to the same value. JSON that limit
	// cuts is not read by its structure, and so is read without it.
	decoded bool
	// half writes no more rows than take half the limit: what the rows
	// are read from, the HTML Markdown becomes or the text of a
	// notebook's output, counts as decoded bytes besides the file.
	half bool
}

func rowsFormats() []rowsFormat {
	tag := func(open, cell, end string) func(int, string) string {
		return func(n int, text string) string {
			return open + strings.Repeat(strings.Replace(cell, "$", text, 1), n) + end
		}
	}
	delimited := func(sep string) func(int, string) string {
		return func(n int, text string) string {
			if n == 0 {
				return ""
			}
			return strings.TrimSuffix(strings.Repeat(`"`+text+`"`+sep, n), sep) + "\n"
		}
	}
	// A record of n members; the text is a string of its own in JSON and
	// YAML, an empty one written with its quotes, so each row is read.
	record := func(open, sep, colon, end string) func(int, string) string {
		return func(n int, text string) string {
			if n == 0 {
				return ""
			}
			var b strings.Builder
			b.WriteString(open)
			for i := range n {
				if i > 0 {
					b.WriteString(sep)
				}
				b.WriteString(`"` + strings.Repeat("k", i+1) + `"` + colon + `"` + text + `"`)
			}
			return b.String() + end
		}
	}
	html := tag("<tr>", "<td>$</td>", "</tr>")
	md := func(n int, text string) string {
		if n == 0 {
			return ""
		}
		return "|" + strings.Repeat(text+"|", n) + "\n"
	}
	// Plain scalars: the decode limit can cut them anywhere.
	yaml := func(n int, text string) string {
		if n == 0 {
			return ""
		}
		return "- k: " + text + "\n"
	}
	return []rowsFormat{
		{name: "html", decoded: true, format: "html", head: "<table>", tail: "</table>", row: html, first: "<tr><td>x</td></tr>"},
		{name: "html, end tags left out", decoded: true, format: "html", head: "<table>", row: tag("<tr>", "<td>$", ""), first: "<tr><td>x"},
		{name: "xhtml", decoded: true, format: "xhtml", head: `<html xmlns="http://www.w3.org/1999/xhtml"><body><table>`, tail: "</table></body></html>", row: html, first: "<tr><td>x</td></tr>"},
		{name: "md", decoded: true, half: true, format: "md", head: "|a|\n|-|\n", row: md, more: 1},
		{name: "csv", decoded: true, format: "csv", row: delimited(","), first: "x\n"},
		{name: "tsv", decoded: true, format: "tsv", row: delimited("\t"), first: "x\n"},
		{name: "json", format: "json", head: "[", tail: `{"k":"x"}]`, row: record("{", ",", ":", "},\n"), more: 1},
		{name: "jsonl", decoded: true, format: "json", row: record("{", ",", ":", "}\n"), more: 1},
		{name: "yaml", decoded: true, format: "yaml", row: yaml, more: 1},
		{name: "ipynb, an HTML table in an output", decoded: true, half: true, format: "ipynb",
			head: `{"cells":[{"cell_type":"code","id":"a","metadata":{},"source":"","execution_count":1,"outputs":[{"output_type":"display_data","metadata":{},"data":{"text/html":"<table>`,
			tail: `</table>"}}]}],"metadata":{},"nbformat":4,"nbformat_minor":5}`, row: html, first: "<tr><td>x</td></tr>"},
	}
}

// file writes count rows of n cells of text.
func (f rowsFormat) file(count, n int, text string) []byte {
	first := f.first
	if text != "" {
		first = ""
	}
	row := f.row(n, text)
	b := make([]byte, 0, len(f.head)+len(first)+count*len(row)+len(f.tail))
	b = append(append(b, f.head...), first...)
	for range count {
		b = append(b, row...)
	}
	return append(b, f.tail...)
}

// tablesKept reads b under a text limit, and with decoded a decode limit
// of the same, with the spans that give a link in a cell its detail, and
// returns the tables kept. The document is not checked here (Validate):
// what that holds is not the reader's.
func tablesKept(format string, b []byte, limit int64, decoded bool) ([]*gofastcore.Table, error) {
	o := &gofastcore.Options{Spans: true, Limits: gofastcore.Limits{MaxTextBytes: limit}}
	if decoded {
		o.Limits.MaxDecodedBytes = limit
	}
	doc, err := (&Extractor{Format: format}).Extract(context.Background(), gofastcore.OwnedBytes(b), int64(len(b)), o)
	if err != nil {
		return nil, err
	}
	var tables []*gofastcore.Table
	for _, p := range doc.Parts {
		for _, b := range p.Blocks {
			if b.Table != nil {
				tables = append(tables, b.Table)
			}
		}
	}
	return tables, nil
}

// skipRows skips the tests of tables of millions of rows with -short, and
// under the race detector: it makes them ten times slower, a minute of
// the suite, and has nothing to find in them, each table being read on
// one goroutine. CI runs them, at both limits, in a step of their own
// without it.
func skipRows(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("reads tables of two million rows")
	}
	if limittest.Race {
		t.Skip("reads tables of two million rows on one goroutine: run without -race")
	}
}

// A table of many small rows takes its rows from the text budget, in
// every reader of tables: go-fast-core's limittest.CheckRows reads two
// million rows of one empty cell, of one cell of one byte and of no cell
// under a limit of 4 and of 16 MiB, and fails where the document keeps
// more rows than the limit holds at gofastcore.RowCost a row, or holds
// more memory than the limit allows. As every case about the text limit
// of this library, it sets the decode limit to the same value
// (TestAmplification).
//
// It is not run under the race detector (skipRows).
func TestTextLimitRows(tt *testing.T) {
	skipRows(tt)
	for _, f := range rowsFormats() {
		type key struct {
			rows  string
			limit int64
		}
		inputs := map[key][]byte{} // written before what reading holds is measured
		for _, r := range limittest.SmallRows {
			row := f.row(r.Cells, r.Text)
			if row == "" {
				continue // the format has no such row
			}
			for _, limit := range []int64{limittest.Low, limittest.High} {
				count := r.Count
				if f.half {
					count = min(count, int(limit/2)/len(row))
				}
				inputs[key{r.Name, limit}] = f.file(count, r.Cells, r.Text)
			}
		}
		limittest.CheckRows(tt, f.name, func(r limittest.Rows, limit int64) (int, error) {
			b, ok := inputs[key{r.Name, limit}]
			if !ok {
				return 0, nil
			}
			tables, err := tablesKept(f.format, b, limit, f.decoded)
			kept := 0
			for _, t := range tables {
				kept += len(t.Rows)
			}
			return kept, err
		})
	}
}

// A cell that is a link has a detail with Options.Spans, its address
// (Table.Cells), which takes gofastcore.DetailCost from the text budget
// beyond the cell and the address, in the tables of a page and of a
// Markdown text. The other tables, of CSV, JSON and YAML, have none. It is
// not run under the race detector (skipRows).
func TestTextLimitDetails(tt *testing.T) {
	skipRows(tt)
	for _, c := range []struct{ name, open, cell, end string }{
		{"html", "<tr>", `<td><a href="h">1</a></td>`, "</tr>"},
		{"md", "|", "[1](h)|", "\n"},
	} {
		type key struct {
			rows  string
			limit int64
		}
		inputs := map[key][]byte{}
		for _, r := range limittest.DetailRows {
			row, head := c.open+strings.Repeat(c.cell, r.Cells)+c.end, "<table>"
			for _, limit := range []int64{limittest.Low, limittest.High} {
				count := r.Count
				if c.name == "md" {
					head = "|" + strings.Repeat("a|", r.Cells) + "\n|" + strings.Repeat("-|", r.Cells) + "\n"
					count = min(count, int(limit/2)/len(row)) // rowsFormat.half
				}
				inputs[key{r.Name, limit}] = []byte(head + strings.Repeat(row, count))
			}
		}
		limittest.CheckDetails(tt, c.name, func(r limittest.Rows, limit int64) ([]*gofastcore.Table, error) {
			return tablesKept(c.name, inputs[key{r.Name, limit}], limit, true)
		})
	}
}

// A table takes from the text budget what go-fast-core's rule says: a
// document whose blocks cost what they do (limittest.TableCost for a
// table, BlockCost and the text for another block) is whole under that
// limit and cut under one byte less. The cases: a page's table with a
// caption, a link, cells that span and rows of one, two and three cells;
// a Markdown table with a short row; a CSV file; the records of a JSON,
// a JSON Lines and a YAML file, whose keys are the header row; and a
// notebook's output.
func TestTableCostExact(t *testing.T) {
	page := `<p>before</p><table><caption>cap</caption><tr><th>a</th><th><a href="http://e/">bb</a></th></tr><tr><td>c</td></tr>` +
		`<tr><td>d</td><td>e</td><td>f</td></tr><tr><td colspan="2">g</td></tr></table>`
	for _, c := range []struct{ format, src string }{
		{"html", page},
		{"xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body>` + page + `</body></html>`},
		{"md", "# H\n\n| a | b |\n|---|---|\n| c | [d](http://e/) |\n| e |\n"},
		{"csv", "a,b,c\nd\n\"e\",f\n"},
		{"tsv", "a\tb\tc\nd\n"},
		{"json", `[{"a": "x", "bb": 1}, {"a": "y"}, {"a": "z", "bb": null}]`},
		{"json", "{\"a\": \"x\", \"bb\": 1}\n{\"a\": \"y\", \"bb\": 2}\n{\"a\": \"z\", \"bb\": 3}\n"},
		{"yaml", "- a: x\n  bb: 1\n- a: y\n  bb: 2\n- a: z\n  bb: 3\n"},
		{"ipynb", nb(codeCell("a", "x", map[string]any{"output_type": "display_data", "metadata": map[string]any{}, "data": map[string]any{"text/html": page}}))},
	} {
		opts := func(limit int64) *gofastcore.Options {
			return &gofastcore.Options{Spans: true, Limits: gofastcore.Limits{MaxTextBytes: limit}}
		}
		doc := extractAs(t, c.format, c.src, opts(0))
		want, tables := int64(0), 0
		for _, p := range doc.Parts {
			for _, b := range p.Blocks {
				if b.Table != nil {
					tables++
					want += limittest.TableCost(b.Table)
					continue
				}
				want += int64(gofastcore.BlockCost + len(b.Text))
			}
		}
		if tables != 1 {
			t.Fatalf("%s: %d tables: %s", c.format, tables, show(doc))
		}
		cut := func(limit int64) bool {
			for _, w := range extractAs(t, c.format, c.src, opts(limit)).AllWarnings() {
				if w.Code == gofastcore.WarnLimitExceeded {
					return true
				}
			}
			return false
		}
		// What is taken beyond the rule.
		more := int64(0)
		for more < 4096 && cut(want+more) {
			more++
		}
		if more != 0 || !cut(want-1) {
			t.Errorf("%s %q: its blocks cost %d; whole from %d on, cut a byte below: %v", c.format, c.src, want, want+more, cut(want-1))
		}
	}
}
