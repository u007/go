// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gob

import (
	"internal/enumtag"
	"reflect"
	"strconv"
	"sync"
)

// A tagged enum is sent as an ordinary struct type, so the wire format does
// not change. The struct has a string field Variant, the variant name, and
// one field P_<variant>_<i> for payload i of each variant:
//
//	type Shape enum { Point; Circle(float64); Rect(float64, float64) }
//
//	struct { Variant string; P_Circle_0 float64; P_Rect_0, P_Rect_1 float64 }
//
// Only the payloads of the active variant are set, and gob does not send zero
// fields. Decoding matches the variant by name; a missing or unknown name, or
// a payload of another variant, is an error. The predeclared Option[T] is an
// enum like any other: None and Some(x), not a pointer.
//
// The payload fields of an enum are unexported; enumtag.Field reads and
// writes them through their address.

// An enumShadow is the struct type sent for an enum type.
type enumShadow struct {
	enum     reflect.Type
	typ      reflect.Type // the struct type sent
	variants []enumtag.Variant
	fields   [][]int // per variant, per payload: index of the field in typ
}

var enumShadowCache sync.Map // map[reflect.Type]*enumShadow; nil for a non-enum

// enumShadowOf returns the shadow of t, or nil if t is not an enum type.
func enumShadowOf(t reflect.Type) *enumShadow {
	if t.Kind() != reflect.Struct {
		return nil
	}
	if s, ok := enumShadowCache.Load(t); ok {
		return s.(*enumShadow)
	}
	var s *enumShadow
	if variants, ok := enumtag.Variants(t); ok {
		s = &enumShadow{enum: t, variants: variants}
		fields := []reflect.StructField{{Name: "Variant", Type: reflect.TypeFor[string]()}}
		for _, v := range variants {
			var idx []int
			for i := range v.N {
				idx = append(idx, len(fields))
				fields = append(fields, reflect.StructField{
					Name: "P_" + v.Name + "_" + strconv.Itoa(i),
					Type: t.Field(v.First + i).Type,
				})
			}
			s.fields = append(s.fields, idx)
		}
		s.typ = reflect.StructOf(fields)
	}
	got, _ := enumShadowCache.LoadOrStore(t, s)
	return got.(*enumShadow)
}

// sentStruct returns the struct type whose fields are sent for the struct
// type t: its shadow for an enum, else t.
func sentStruct(t reflect.Type) reflect.Type {
	if s := enumShadowOf(t); s != nil {
		return s.typ
	}
	return t
}

// shadow returns the shadow value of the enum value v.
func (s *enumShadow) shadow(v reflect.Value) reflect.Value {
	tag := int(v.Field(0).Uint())
	if tag >= len(s.variants) {
		errorf("invalid enum tag %d of type %s", tag, s.enum)
	}
	if !v.CanAddr() {
		c := reflect.New(s.enum).Elem()
		c.Set(v)
		v = c
	}
	variant := s.variants[tag]
	sv := reflect.New(s.typ).Elem()
	sv.Field(0).SetString(variant.Name)
	for i, f := range s.fields[tag] {
		sv.Field(f).Set(enumtag.Field(v, variant.First+i))
	}
	return sv
}

// set sets the enum value v from the decoded shadow value sv.
func (s *enumShadow) set(v, sv reflect.Value) {
	name := sv.Field(0).String()
	tag := -1
	for i, variant := range s.variants {
		if variant.Name == name {
			tag = i
		}
	}
	switch {
	case name == "":
		errorf("no variant for enum type %s", s.enum)
	case tag < 0:
		errorf("unknown variant %q for enum type %s", name, s.enum)
	}
	for t, fields := range s.fields {
		for _, f := range fields {
			if t != tag && !sv.Field(f).IsZero() {
				errorf("field %s of variant %s set for enum type %s with variant %s", s.typ.Field(f).Name, s.variants[t].Name, s.enum, name)
			}
		}
	}
	nv := reflect.New(s.enum).Elem()
	enumtag.Field(nv, 0).SetUint(uint64(tag))
	for i, f := range s.fields[tag] {
		enumtag.Field(nv, s.variants[tag].First+i).Set(sv.Field(f))
	}
	v.Set(nv)
}
