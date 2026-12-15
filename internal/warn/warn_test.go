package warn

import (
	"context"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// The sentences are go-fast-ooxml's, go-fast-msbin's and go-fast-xml's,
// word for word.
func TestTableCutsMessage(t *testing.T) {
	var none, one, open, many TableCuts
	one.Cut(21)
	open.Open(100)
	for i := 1; i <= 10; i++ {
		many.Cut(i)
	}
	many.Open(3)
	many.Open(5)
	for _, c := range []struct {
		cuts *TableCuts
		want string
	}{
		{&none, "the body is cut off there"},
		{&one, "the table is cut off after its row 21; the body is cut off there"},
		{&open, "reading stopped inside a table, which has its rows up to row 100; rows after it, if the file has any, are not read; the body is cut off there"},
		{&many, "10 tables are cut off: after their rows 1, 2, 3, 4, 5, 6, 7, 8, in the order of their blocks (the first 8); " +
			"reading stopped inside 2 tables, which have their rows up to rows 3, 5, in the order of their blocks; rows after those, if the file has any, are not read; the body is cut off there"},
	} {
		if got := c.cuts.Message("the body is cut off there"); got != c.want {
			t.Errorf("got  %s\nwant %s", got, c.want)
		}
	}
}

// A table read whole has taken BlockCost, RowCost for each row and
// CellCost for each cell of its grid, whatever the widths of its rows; a row there is no room for
// spends the budget and is not counted.
func TestRowFit(t *testing.T) {
	const limit = gofastcore.BlockCost + 3*gofastcore.RowCost + 3*4*gofastcore.CellCost
	_, budget := gofastcore.WithTextBudgetFor(context.Background(), gofastcore.Limits{MaxTextBytes: limit}, 0)
	fit := RowFit{Budget: budget}
	for i, width := range []int{2, 4, 1} {
		if !fit.Add(width, width) {
			t.Fatalf("row %d did not fit", i+1)
		}
	}
	if fit.Taken != limit || budget.Left() != 0 {
		t.Fatalf("taken %d, left %d", fit.Taken, budget.Left())
	}
	if fit.Add(4, 4) || !budget.Spent() || fit.Taken != limit {
		t.Errorf("a fourth row: taken %d, spent %v", fit.Taken, budget.Spent())
	}
}
