// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package epub

import (
	"bytes"
	"errors"
	"io"
	"math/rand"
	"slices"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-core/picture"
)

// watched counts how often a member is opened and closed, and what is read
// of it, one time after the other.
type watched struct {
	opened, closed, read int
}

type watchedReader struct {
	io.ReadCloser
	w *watched
}

func (r watchedReader) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	r.w.read += n
	return n, err
}

func (r watchedReader) Close() error {
	r.w.closed++
	return r.ReadCloser.Close()
}

// TestHead: the beginning of a member is read in one go, however often more
// of it is asked for: it is opened once, no byte is read twice, each is
// taken once from the room for pictures and none from what the text is read
// with. The member is closed on every path, which gives back the state that
// it is decompressed with.
func TestHead(t *testing.T) {
	const limit = 1 << 20 // and 8 times that for pictures
	content := make([]byte, 300_000)
	for i, r := 0, rand.New(rand.NewSource(1)); i < len(content); i++ {
		content[i] = "0123456789abcdef"[r.Intn(16)] // half the size in the archive
	}
	data := zipOf(t, "a", string(content), "empty", "")
	damaged := bytes.Clone(data)
	for i := 50_000; i < 50_100; i++ {
		damaged[i] ^= 0xFF
	}
	steps := []int{4 << 10, 16 << 10, 64 << 10, 256 << 10, 1 << 20}

	for name, c := range map[string]struct {
		data   []byte
		member string
		steps  []int
		left   int64 // the room for pictures, 0 for all of it
		want   []int // the bytes given at each step
		all    bool  // at the last one
		takes  int64
		unread bool // use is not called
	}{
		"one step":                {data, "a", steps[:1], 0, []int{4 << 10}, false, 4 << 10, false},
		"several":                 {data, "a", steps[:4], 0, []int{4 << 10, 16 << 10, 64 << 10, 256 << 10}, false, 256 << 10, false},
		"to the end":              {data, "a", steps, 0, []int{4 << 10, 16 << 10, 64 << 10, 256 << 10, 300_000}, true, 1 << 20, false},
		"empty":                   {data, "empty", steps[:1], 0, []int{0}, true, 4 << 10, false},
		"none asked for":          {data, "a", nil, 0, nil, false, 0, false},
		"no room for the third":   {data, "a", steps[:3], picture.Floor + 20<<10, []int{4 << 10, 16 << 10, 0}, true, 16 << 10, false},
		"no room":                 {data, "a", steps[:1], picture.Floor - 1, nil, false, -picture.Floor, true},
		"no such member":          {data, "b", steps[:1], 0, nil, false, -picture.Floor, true},
		"damaged after 100,000":   {damaged, "a", steps[:3], 0, []int{4 << 10, 16 << 10, 64 << 10}, false, 64 << 10, false},
		"damaged, up to the last": {damaged, "a", steps[4:], 0, []int{-1}, true, 1 << 20, false},
	} {
		a, err := Open(c.data, -1, 1<<30)
		if err != nil {
			t.Fatal(err)
		}
		w := &watched{}
		for _, m := range a.Members {
			open := m.open
			m.open = func() (io.ReadCloser, error) {
				w.opened++
				rc, err := open()
				return watchedReader{rc, w}, err
			}
		}
		_, budget := gofastcore.WithDecodeBudget(t.Context(), gofastcore.Limits{MaxDecodedBytes: limit}, 0)
		if c.left > 0 {
			budget.TakePicture(0, budget.PictureLeft()-c.left)
		}
		room, text := budget.PictureLeft(), budget.Left()
		var got []int
		called, all := false, false
		a.Head(c.member, budget, func(first func(int) ([]byte, bool)) {
			called = true
			for i, n := range c.steps {
				var b []byte
				b, all = first(n)
				if !bytes.HasPrefix(content, b) && c.want[i] >= 0 {
					t.Errorf("%s: other bytes than those of the member", name)
				}
				got = append(got, len(b))
			}
		})
		if len(c.want) == 1 && c.want[0] < 0 && len(got) == 1 && got[0] < len(content) {
			got[0] = -1 // how far a damaged member is read is not settled here
		}
		if !slices.Equal(got, c.want) || all != c.all || called == c.unread {
			t.Errorf("%s: %d bytes, all %v, called %v; want %d, %v", name, got, all, called, c.want, c.all)
		}
		if n := room - budget.PictureLeft(); n != c.takes+picture.Floor || budget.Left() != text {
			t.Errorf("%s: %d taken from the room for pictures, want %d; %d of that for text", name, n, c.takes+picture.Floor, text-budget.Left())
		}
		opens := 1
		if c.unread {
			opens = 0
		}
		if w.opened != opens || w.closed != opens || w.read > int(max(c.takes, 0)) {
			t.Errorf("%s: opened %d times, closed %d, %d bytes read of %d asked for", name, w.opened, w.closed, w.read, c.takes)
		}
	}

	// Also where use does not return, and where the member does not open.
	a, err := Open(data, -1, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	m, w := a.byName["a"], &watched{}
	open := m.open
	m.open = func() (io.ReadCloser, error) {
		rc, err := open()
		return watchedReader{rc, w}, err
	}
	func() {
		defer func() { recover() }()
		a.Head("a", nil, func(first func(int) ([]byte, bool)) {
			first(10)
			panic("a decoder of pictures")
		})
	}()
	if w.closed != 1 {
		t.Errorf("after a panic: closed %d times", w.closed)
	}
	m.open = func() (io.ReadCloser, error) { return nil, errors.New("no") }
	a.Head("a", nil, func(func(int) ([]byte, bool)) { t.Error("called for a member that does not open") })
}

// TestPacked: members with the same bytes in the archive have the same
// Packed, whatever their names, and no others.
func TestPacked(t *testing.T) {
	a, err := Open(zipOf(t, "a", "one", "b", "one", "c", "two"), -1, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	a.byName["d"] = &Member{Name: "d", file: a.byName["a"].file}
	seen := map[Packed]string{}
	for _, name := range []string{"a", "b", "c", "missing"} {
		if was, ok := seen[a.Packed(name)]; ok {
			t.Errorf("%s and %s are one", name, was)
		}
		seen[a.Packed(name)] = name
	}
	if a.Packed("d") != a.Packed("a") {
		t.Error("two names of the same bytes differ")
	}
}
