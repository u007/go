// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package enumtag reads the layout of a tagged enum type through reflect.
//
// An enum lowers to a struct. Field 0 is a uint8 named _tag whose struct tag
// is go:enum:"Name:n;...": one entry per variant in tag order, where n is the
// number of payload fields of that variant. The payload fields follow the tag
// field in variant order.
package enumtag

import (
	"reflect"
	"unicode"
	"unsafe"
)

// A Variant describes one variant of an enum type.
type Variant struct {
	Name  string
	Tag   int // the value of the _tag field
	First int // the field index of the first payload
	N     int // the number of payloads
}

// enumField returns field 0 of t if t is a struct whose first field is the
// _tag uint8 field of an enum.
func enumField(t reflect.Type) (reflect.StructField, bool) {
	if t.Kind() != reflect.Struct || t.NumField() == 0 {
		return reflect.StructField{}, false
	}
	f0 := t.Field(0)
	if f0.Name != "_tag" || f0.Type.Kind() != reflect.Uint8 {
		return reflect.StructField{}, false
	}
	return f0, true
}

// each calls yield for the variants of t in tag order until yield returns
// false. It reports whether t is an enum type with a well-formed tag; a
// malformed entry stops the walk before it is yielded.
func each(t reflect.Type, yield func(Variant) bool) bool {
	f0, ok := enumField(t)
	if !ok {
		return false
	}
	return eachTag(t, f0, yield)
}

// isVariantName reports whether s is a Go identifier. A name that is not one
// would make the shadow field names that gob builds invalid, so a tag that
// contains one is malformed.
func isVariantName(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		if c == '_' || unicode.IsLetter(c) || unicode.IsDigit(c) && i > 0 {
			continue
		}
		return false
	}
	return true
}

// eachTag is each for a type whose field 0 is f0, so a caller that already
// probed field 0 does not probe it again.
func eachTag(t reflect.Type, f0 reflect.StructField, yield func(Variant) bool) bool {
	const prefix = `go:enum:"`
	tag := string(f0.Tag)
	if len(tag) <= len(prefix) || tag[:len(prefix)] != prefix || tag[len(tag)-1] != '"' {
		return false
	}
	tag = tag[len(prefix) : len(tag)-1]
	first := 1
	for i := 0; ; i++ {
		colon := 0
		for colon < len(tag) && tag[colon] != ':' {
			colon++
		}
		end := colon + 1
		n := 0
		for end < len(tag) && tag[end] >= '0' && tag[end] <= '9' {
			n = n*10 + int(tag[end]-'0')
			if n > t.NumField() {
				return false // also stops the multiply from overflowing
			}
			end++
		}
		if colon == 0 || colon >= len(tag) || end == colon+1 || first+n > t.NumField() ||
			(end < len(tag) && tag[end] != ';') || !isVariantName(tag[:colon]) {
			return false
		}
		if !yield(Variant{Name: tag[:colon], Tag: i, First: first, N: n}) {
			return true
		}
		if end == len(tag) {
			return true
		}
		first += n
		tag = tag[end+1:]
	}
}

// Lookup returns the variant that the enum value v holds. It reports false
// if v is not an enum or its tag selects no variant.
func Lookup(v reflect.Value) (Variant, bool) {
	t := v.Type()
	f0, ok := enumField(t)
	if !ok {
		return Variant{}, false
	}
	want := int(v.Field(0).Uint())
	var found Variant
	ok = false
	eachTag(t, f0, func(x Variant) bool {
		if x.Tag == want {
			found, ok = x, true
			return false
		}
		return true
	})
	return found, ok
}

// Variants returns the variants of t indexed by tag, and reports whether t is
// an enum type with a well-formed tag. A tag that names a variant twice is
// malformed: a shadow struct built from it would have duplicate fields.
func Variants(t reflect.Type) ([]Variant, bool) {
	var vs []Variant
	dup := false
	ok := each(t, func(v Variant) bool {
		for _, w := range vs {
			if w.Name == v.Name {
				dup = true
				return false
			}
		}
		vs = append(vs, v)
		return true
	})
	if dup || !ok {
		return nil, false
	}
	return vs, true
}

// Field returns field i of the addressable enum value v as a value that can
// be read and set although the field is unexported. Index 0 is the tag.
func Field(v reflect.Value, i int) reflect.Value {
	f := v.Type().Field(i)
	return reflect.NewAt(f.Type, unsafe.Add(unsafe.Pointer(v.UnsafeAddr()), f.Offset)).Elem()
}

// IsOption reports whether t is an instance of the predeclared Option type.
func IsOption(t reflect.Type) bool {
	const prefix = "Option["
	name := t.Name()
	return t.PkgPath() == "" && len(name) > len(prefix) && name[:len(prefix)] == prefix
}

// IsNone reports whether v is an Option value that holds None.
func IsNone(v reflect.Value) bool {
	return v.Kind() == reflect.Struct && v.NumField() > 0 && IsOption(v.Type()) && v.Field(0).Uint() == 0
}
