// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package enumtag_test

import (
	. "internal/enumtag"
	"reflect"
	"testing"
)

type shape enum {
	Point
	Rect(int, int)
	Circle(float64)
}

func TestVariants(t *testing.T) {
	got, ok := Variants(reflect.TypeFor[shape]())
	want := []Variant{{"Point", 0, 1, 0}, {"Rect", 1, 1, 2}, {"Circle", 2, 3, 1}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("Variants = %v, %v; want %v", got, ok, want)
	}
	if v, ok := Lookup(reflect.ValueOf(shape_Circle(1))); !ok || v != want[2] {
		t.Errorf("Lookup(Circle) = %v, %v", v, ok)
	}
	if !IsOption(reflect.TypeFor[Option[int]]()) || IsOption(reflect.TypeFor[shape]()) {
		t.Error("IsOption is wrong")
	}
}

func TestMalformed(t *testing.T) {
	good := reflect.StructOf([]reflect.StructField{
		{Name: "_tag", PkgPath: "enumtag_test", Type: reflect.TypeFor[uint8](), Tag: `go:enum:"A:1;B:0"`},
		{Name: "_A_0", PkgPath: "enumtag_test", Type: reflect.TypeFor[int]()},
	})
	if _, ok := Variants(good); !ok {
		t.Errorf("Variants rejects a well-formed tag")
	}
	for _, tag := range []reflect.StructTag{
		``, `json:"x"`, `go:enum:""`, `go:enum:"A"`, `go:enum:"A:"`, `go:enum:":1"`,
		`go:enum:"A:1x"`, `go:enum:"A:2"`, `go:enum:"A:0;"`, `go:enum:"A:0`,
		`go:enum:"A B:1"`, `go:enum:"1A:1"`, `go:enum:"A:9223372036854775807"`,
	} {
		typ := reflect.StructOf([]reflect.StructField{
			{Name: "_tag", PkgPath: "enumtag_test", Type: reflect.TypeFor[uint8](), Tag: tag},
			{Name: "_A_0", PkgPath: "enumtag_test", Type: reflect.TypeFor[int]()},
		})
		if _, ok := Variants(typ); ok {
			t.Errorf("Variants accepts tag %q", tag)
		}
	}
}

// TestVariantsDuplicateName checks that a tag naming one variant twice is
// malformed: a shadow struct built from it would have duplicate fields.
func TestVariantsDuplicateName(t *testing.T) {
	typ := reflect.StructOf([]reflect.StructField{
		{Name: "_tag", PkgPath: "enumtag_test", Type: reflect.TypeFor[uint8](), Tag: `go:enum:"A:1;A:1"`},
		{Name: "_A_0", PkgPath: "enumtag_test", Type: reflect.TypeFor[int]()},
		{Name: "_A_1", PkgPath: "enumtag_test", Type: reflect.TypeFor[int]()},
	})
	if _, ok := Variants(typ); ok {
		t.Errorf("Variants accepts a tag that names variant A twice")
	}
}
