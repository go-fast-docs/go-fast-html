// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

package gofasthtml

import (
	"reflect"
	"strings"
	"testing"

	"github.com/go-fast-docs/go-fast-core"
	"github.com/go-fast-docs/go-fast-html/internal/blocks"
)

// fill sets every field of v, and of the structs, arrays and maps in it,
// to a value that is not its zero value.
func fill(v reflect.Value) {
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(1)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(1)
	case reflect.String:
		v.SetString("x")
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0))
	case reflect.Array:
		for i := range v.Len() {
			fill(v.Index(i))
		}
	case reflect.Struct:
		for _, field := range v.Fields() {
			if field.CanSet() {
				fill(field)
			}
		}
	}
}

// TestNotebookMergeEveryField: what reading one output or cell found
// reaches the notebook's result, whatever field of blocks.Result it is
// in. A field left out is named here with its reason; a field added to
// the struct and not to the merge fails this test.
func TestNotebookMergeEveryField(t *testing.T) {
	const own = "the notebook's metadata is in its JSON, not in the HTML of its cells"
	leftOut := map[string]string{
		"Meta": own, "Title": own, "TitleCut": own, "MetaCut": own, "AuthorsLeftOut": own, "KeywordsLeftOut": own,
		"MetaNamesLeftOut": own, "LangLeftOut": own, "TitleCleaned": own, "MetaCleaned": own,
		"NoteRefs": "a notebook has no other member to refer to (Config.Link)",
	}
	var full blocks.Result
	fill(reflect.ValueOf(&full).Elem())
	full.Tables.Cut(3) // its fields are not exported
	r := &nbReader{agg: &blocks.Result{}}
	r.merge(walked{res: &full, flattened: 1, replaced: 1})
	got := reflect.ValueOf(r.agg).Elem()
	for i := range got.NumField() {
		name := got.Type().Field(i).Name
		_, out := leftOut[name]
		if got.Field(i).IsZero() != out {
			t.Errorf("%s: merged %v, named as left out %v", name, !got.Field(i).IsZero(), out)
		}
	}
	if r.flattened != 1 || r.replaced != 1 {
		t.Errorf("flattened %d, replaced %d", r.flattened, r.replaced)
	}
}

// What a frame's data: address in a notebook's output was found to be is
// reported, as it is of a page: an encoding named and not decoded, bytes
// not valid in the encoding read, an encoding recognised from the bytes.
func TestNotebookDataAddressReported(t *testing.T) {
	out := func(html string) map[string]any {
		return map[string]any{"output_type": "display_data", "metadata": map[string]any{}, "data": map[string]any{"text/html": html}}
	}
	doc := nbDoc(t, nb(codeCell("a", "x",
		out(`<iframe src="data:text/html;charset=x-bogus,<p>one</p>"></iframe>`),
		out(`<iframe src="data:text/html;charset=utf-8,<p>a%FFb</p>"></iframe>`),
		out(`<iframe src="data:text/html,<p>L'%E9t%E9 dernier, au caf%E9, une na%EFve m%E8re et son %E9l%E8ve ont parl%E9 fran%E7ais.</p>"></iframe>`))), nil)
	codes := warnCodes(doc)
	for _, code := range []string{WarnCharsetUnsupported, gofastcore.WarnTextUnmappedGlyphs, gofastcore.WarnTextEncodingDetected} {
		if !strings.Contains(codes, code) {
			t.Errorf("no %s: %s", code, codes)
		}
	}
}
