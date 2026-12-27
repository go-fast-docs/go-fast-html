// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
)

// asked is a context that counts how often its reader asks whether it is
// done, and is done from the given time on (0: never).
type asked struct {
	context.Context
	times, doneAt atomic.Int64
}

func (c *asked) Err() error {
	if n, at := c.times.Add(1), c.doneAt.Load(); at > 0 && n >= at {
		return context.Canceled
	}
	return nil
}

// checkStops checks that reading data asks at least least times whether
// the context is done, and that where it is, at any of them, Extract
// gives its error and no document.
func checkStops(t *testing.T, data []byte, opts *gofastcore.Options, least int64) {
	t.Helper()
	ctx := &asked{Context: t.Context()}
	if _, err := Extract(ctx, bytes.NewReader(data), int64(len(data)), opts); err != nil {
		t.Fatal(err)
	}
	all := ctx.times.Load()
	if all < least {
		t.Errorf("the context is asked %d times, want %d or more", all, least)
	}
	for _, at := range []int64{2, all / 4, all / 2, all * 3 / 4, all * 9 / 10} {
		ctx := &asked{Context: t.Context()}
		ctx.doneAt.Store(at)
		doc, err := Extract(ctx, bytes.NewReader(data), int64(len(data)), opts)
		if doc != nil || !errors.Is(err, context.Canceled) {
			t.Errorf("done at %d of %d: document %v, %v", at, all, doc != nil, err)
		}
	}
}

// One cell of a notebook can hold any number of outputs, each decoded on
// its own, and those of one stream joined before they are read as text:
// what stops it is looked for at each.
func TestStopsInNotebookOutputs(t *testing.T) {
	const outputs = 2000
	src := `{"nbformat":4,"cells":[{"cell_type":"code","source":"","outputs":[` +
		strings.Repeat(`{"output_type":"stream","name":"stdout","text":"a"},`, outputs) + `{}]}]}`
	checkStops(t, []byte(src), &gofastcore.Options{Name: "x.ipynb"}, outputs)
}
