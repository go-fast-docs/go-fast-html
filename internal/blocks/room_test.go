// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package blocks

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/limittest"
	"github.com/go-fast-docs/go-fast-html/internal/dom"
	"github.com/go-fast-docs/go-fast-html/internal/md"
)

// walkRoom walks page under a text limit, its tree held to what the limit
// leaves (dom.Options.Room) or, with whole, made of all of the page.
func walkRoom(t *testing.T, page string, limit int64, spans, whole bool) (*Result, int64, bool) {
	t.Helper()
	ctx, text := gofastcore.WithTextBudgetFor(context.Background(), gofastcore.Limits{MaxTextBytes: limit}, 0)
	defer text.Close()
	opt := dom.Options{Links: spans}
	if left := text.Left(); !whole {
		opt.Room = &left
	}
	d, err := dom.Parse(ctx, []byte(page), opt)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Walk(ctx, d.Root, Config{Spans: spans, Budget: text, Source: func(i int) int64 { return int64(i) }})
	if err != nil {
		t.Fatal(err)
	}
	return res, max(text.Left(), 0), d.Full
}

// misplaced reports whether the page has text or an element among a
// table's rows, which the parser puts in front of the table, or a caption
// after some of its rows, which is read before them.
func misplaced(t *testing.T, page string) bool {
	d, err := dom.Parse(context.Background(), []byte(page), dom.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for n := d.Root; n != nil; {
		if n.Prev != nil && (n.Prev.Start > n.Start || n.Name == "caption") {
			return true
		}
		switch {
		case n.FirstChild != nil:
			n = n.FirstChild
		default:
			for n != nil && n.Next == nil {
				n = n.Parent
			}
			if n != nil {
				n = n.Next
			}
		}
	}
	return false
}

// roomPages are pages of tables in every place the parser counts their
// rows in, and in places it does not: in a note, a cell, a template, a
// list, an element whose content is no block.
func roomPages() []string {
	table := "<table><caption>c</caption><thead><tr><th>a</th><th><a href='#x'>b1</a></th></tr></thead><tr><td colspan=3>x</td>" +
		"<tr><tr><td rowspan=2>One two<td><a href=h>link</a><td><a href='q'>a<b>b</b></a><tfoot><tr><td>e&amp;f</td></tr></table>"
	var pages []string
	for name := range strings.FieldsSeq("html body div center main section article header footer aside nav form fieldset figure blockquote ul ol menu dir li dl dd dt " +
		"details span font a b big em i s small strong u p pre button select template noscript svg object iframe textarea title summary h1 label del ins q custom-x table caption td tr") {
		pages = append(pages, "<p>before</p><"+name+" id=n>"+table+"</"+name+"><p>after</p>"+table)
	}
	spaced := strings.ReplaceAll(table, "><", ">\n  <")
	pages = append(pages, spaced, "<p>a</p>\n"+spaced+"\n b \n"+spaced, "<b>a "+spaced+" b</b>", "<pre>\n"+spaced+"\n</pre>",
		"<div style='white-space: pre'>\n"+spaced+"\n</div>", spaced+"<pre>\n"+spaced+"\n</pre>"+spaced)
	rows := strings.Repeat("<tr><td>one</td><td>two</td></tr>", 5)
	pages = append(pages, "<table><tfoot>"+rows+"</tfoot><tbody>"+rows+"</tbody><thead>"+rows+"</thead><tbody>"+rows+"</tbody></table>",
		"<table><thead>"+rows+"</thead><tfoot>"+rows+"</tfoot><tbody>"+rows+rows+"</tbody></table><p>after</p>")
	for _, attr := range []string{"role=doc-footnote", "epub:type=footnote", "role=doc-pagebreak title=3", "hidden", "style='display:none'", "epub:type='pagebreak'"} {
		pages = append(pages, "<div "+attr+">"+table+"</div>"+table, "<p>x</p>"+strings.Replace(table, "<table>", "<table "+attr+">", 1)+"y"+table)
	}
	return append(pages,
		"<table><tr><tr><tr></table>"+table,
		"<table>text<tr>more<td>cell<table><tr><td>in</table></td></tr>last</table>",
		"<table><tr><template><td>t</td></template><td>u<tr><script>f()</script><td>v<script>g()</script></table>",
		"<table><td>no row<td>two<tr><td>\x00\x01ab</table>",
		strings.Repeat("<div>", 600)+table)
}

// TestRoomChangesNothing: a tree that ends at the row of a table the text
// budget has no room for gives what the tree of the whole page gives, at
// every limit: the same blocks, the same cut and the same budget left.
// The one difference is what is written past that row and given before the
// table: text misplaced among the rows, which the parser puts in front of
// the table, and a caption after them. It is not read, as those rows are
// not.
//
// Under the race detector, which makes it several times slower and has
// nothing to find in it (one goroutine), it reads fewer random pages at
// fewer limits; without it, as CI's 32-bit tests run it, all of them.
func TestRoomChangesNothing(t *testing.T) {
	pages := roomPages()
	r := rand.New(rand.NewPCG(1, 2))
	parts := strings.Fields("_ _ _ <table> <table> </table> <tr> <tr> </tr> <td> <td> <td> </td> <th> <tbody> </tbody> <thead> <caption> </caption> <div> </div> <p> <a_href=h> </a> x yy <b> </b> <ul> <li> </ul> <br> <form> </form> <template> </template> <td_colspan=9> <td_rowspan=3> <col> <svg> </svg> <select> </select>")
	random, limits := 250, int64(100)
	if limittest.Race {
		random, limits = 50, 25
	}
	for range random {
		var b strings.Builder
		for range 4 + r.IntN(40) {
			b.WriteString(strings.ReplaceAll(parts[r.IntN(len(parts))], "_", " "))
		}
		pages = append(pages, b.String())
	}
	ended := 0
	for _, page := range pages {
		moved := misplaced(t, page)
		for _, spans := range []bool{false, true} {
			_, left, _ := walkRoom(t, page, math.MaxInt32, spans, true)
			most := math.MaxInt32 - left
			step := max(most/limits, 1)
			for limit := int64(1); limit <= most+1; limit += step {
				want, wantLeft, _ := walkRoom(t, page, limit, spans, true)
				got, gotLeft, full := walkRoom(t, page, limit, spans, false)
				if full {
					ended++
				}
				if full && !got.Cut {
					t.Fatalf("limit %d, spans %v: the tree ended and the walk did not\n%s", limit, spans, page)
				}
				if full && moved {
					if !want.Cut {
						t.Fatalf("limit %d, spans %v: the tree ended in a page there is room for\n%s", limit, spans, page)
					}
					continue
				}
				if full {
					// An element the table stands in ends where the tree
					// does, and so does the block of its other text.
					for _, r := range []*Result{got, want} {
						for i := range r.Blocks {
							if b := &r.Blocks[i]; b.Table == nil {
								b.Loc.Length = 0
							}
						}
					}
				}
				if !reflect.DeepEqual(got, want) || gotLeft != wantLeft {
					t.Fatalf("limit %d, spans %v, tree ended %v:\n got %s left %d\nwant %s left %d\n%s", limit, spans, full, showRoom(got), gotLeft, showRoom(want), wantLeft, page)
				}
			}
		}
	}
	if ended < 1000 {
		t.Errorf("only %d trees ended before their page", ended)
	}
}

func showRoom(r *Result) string {
	var b strings.Builder
	for _, x := range r.Blocks {
		fmt.Fprintf(&b, "%v %q %+v; ", x.Kind, x.Text, x.Loc)
		if x.Table != nil {
			fmt.Fprintf(&b, "%q; ", x.Table.Rows)
		}
	}
	return fmt.Sprintf("%s cut %v tables %+v", b.String(), r.Cut, r.Tables)
}

// TestMarkdownRoomChangesNothing: the same of the HTML a Markdown text
// becomes, which ends at the row there is no room for. Under the race
// detector it reads every other limit (TestRoomChangesNothing).
func TestMarkdownRoomChangesNothing(t *testing.T) {
	table := "| a | b |\n|---|---|\n| 1 | [x](y) |\n| 2 |\n| 3 | 4 | 5 |\n\n"
	ended, step := 0, int64(1)
	if limittest.Race {
		step = 2
	}
	for _, src := range []string{
		"Text.\n\n" + table + "After.\n\n" + table,
		"> " + strings.ReplaceAll(table, "\n", "\n> ") + "\n\n- item\n\n  " + strings.ReplaceAll(table, "\n", "\n  "),
		"<div>\n\n" + table + "</div>\n\n" + table,
		"<template>\n\n" + table + "</template>\n\n" + table,
		"a <b>b</b>\n\n" + table,
		"<div role=\"doc-footnote\">\n\n" + table + "</div>\n" + table,
		"Note[^1].\n\n[^1]: text\n\n    " + strings.ReplaceAll(table, "\n", "\n    ") + "\n" + table,
	} {
		read := func(limit int64, whole bool) (*Result, bool) {
			d, err := md.Parse(context.Background(), src)
			if err != nil {
				t.Fatal(err)
			}
			room := limit
			if whole {
				room = math.MaxInt64
			}
			h := d.Render(math.MaxInt32, room)
			res, _, _ := walkRoom(t, string(h.B), limit, true, true)
			for i := range res.Blocks {
				res.Blocks[i].Loc = gofastcore.Location{Offset: int64(h.Source(int(res.Blocks[i].Loc.Offset)))}
			}
			return res, h.Full
		}
		for limit := int64(1); limit < 1600; limit += step {
			want, _ := read(limit, true)
			got, full := read(limit, false)
			if full {
				ended++
			}
			if full && !got.Cut || !reflect.DeepEqual(got, want) {
				t.Fatalf("limit %d, ended %v:\n got %s\nwant %s\n%s", limit, full, showRoom(got), showRoom(want), src)
			}
		}
	}
	if ended < 1000 {
		t.Errorf("only %d texts ended before their end", ended)
	}
}
