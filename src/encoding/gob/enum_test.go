// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package gob

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

type enumShape enum {
	Point
	Circle(float64)
	Rect(float64, float64)
}

type enumBox struct{ N int }

type enumNode enum {
	Leaf(int)
	Pair(*enumNode, *enumNode)
	Boxed(enumBox)
	List([]enumShape)
	lower(string)
}

type enumResult[T any] enum {
	Ok(T)
	Err(string)
}

type enumHolder struct {
	S enumShape
	N enumNode
	O Option[*int]
	R enumResult[int]
	I any
}

func gobRoundTrip(t *testing.T, in, out any) error {
	t.Helper()
	var buf bytes.Buffer
	if err := NewEncoder(&buf).Encode(in); err != nil {
		t.Fatalf("Encode(%v): %v", in, err)
	}
	return NewDecoder(&buf).Decode(out)
}

func TestEnumRoundTrip(t *testing.T) {
	Register(enumShape_Point())
	one := 1
	leaf := enumNode_Leaf(3)
	values := []any{
		enumShape_Point(),
		enumShape_Circle(2.5),
		enumShape_Rect(3, 4),
		enumNode_Leaf(0),
		enumNode_Pair(&leaf, nil),
		enumNode_Boxed(enumBox{N: 7}),
		enumNode_List([]enumShape{enumShape_Point(), enumShape_Circle(1)}),
		enumNode_lower("x"),
		enumResult_Ok(5),
		enumResult_Err[int]("bad"),
		Option[int]{},
		Some(5),
		Some(Option[int]{}),
		enumHolder{},
		enumHolder{S: enumShape_Circle(1), N: enumNode_Pair(nil, &leaf), O: Some(&one), R: enumResult_Err[int]("x"), I: enumShape_Rect(1, 2)},
		[]enumShape{enumShape_Rect(1, 2), enumShape_Point()},
		map[string]enumShape{"a": enumShape_Circle(1)},
	}
	for _, in := range values {
		out := reflect.New(reflect.TypeOf(in))
		if err := gobRoundTrip(t, in, out.Interface()); err != nil {
			t.Errorf("Decode(%v): %v", in, err)
			continue
		}
		if !reflect.DeepEqual(out.Elem().Interface(), in) {
			t.Errorf("round trip of %v = %v", in, out.Elem().Interface())
		}
	}
}

// A Some whose payload is nil keeps its variant, unlike a nil pointer.
func TestEnumSomeNil(t *testing.T) {
	var np *int
	var out Option[*int]
	if err := gobRoundTrip(t, Some(np), &out); err != nil || out != Some(np) {
		t.Errorf("round trip of Some(nil) = %v, %v; want Some(nil)", out, err)
	}
}

// The wire type is an ordinary struct, so a plain struct decodes from it.
func TestEnumWireStruct(t *testing.T) {
	var out struct {
		Variant  string
		P_Rect_1 float64
	}
	if err := gobRoundTrip(t, enumShape_Rect(3, 4), &out); err != nil || out.Variant != "Rect" || out.P_Rect_1 != 4 {
		t.Errorf("decode of Rect(3, 4) as a struct = %+v, %v", out, err)
	}
}

func TestEnumDecodeErrors(t *testing.T) {
	type wire struct {
		Variant    string
		P_Circle_0 float64
		P_Rect_0   float64
	}
	tests := []struct {
		in   wire
		want string
	}{
		{wire{P_Circle_0: 1}, "no variant for enum type"},
		{wire{Variant: "Square"}, `unknown variant "Square"`},
		{wire{Variant: "Circle", P_Circle_0: 1, P_Rect_0: 2}, "field P_Rect_0 of variant Rect set"},
	}
	for _, tt := range tests {
		s := enumShape_Circle(9)
		err := gobRoundTrip(t, tt.in, &s)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("Decode(%+v) error = %v, want %q", tt.in, err, tt.want)
		}
		if s != enumShape_Circle(9) {
			t.Errorf("Decode(%+v) changed the value to %v", tt.in, s)
		}
	}
}

// TestEnumDecodeUnchangedOnError checks that a failed decode leaves the target
// as it was. The input is a shadow struct with an empty or unknown variant.
func TestEnumDecodeUnchangedOnError(t *testing.T) {
	orig := enumShape_Rect(3, 4)
	s := enumShadowOf(reflect.TypeFor[enumShape]())
	for _, name := range []string{"", "Nope"} {
		var buf bytes.Buffer
		sv := reflect.New(s.typ).Elem()
		sv.Field(0).SetString(name)
		if err := NewEncoder(&buf).Encode(sv.Interface()); err != nil {
			t.Fatalf("Encode shadow %q: %v", name, err)
		}
		e := orig
		if err := NewDecoder(&buf).Decode(&e); err == nil {
			t.Errorf("Decode(variant %q) returned nil error", name)
		}
		if e != orig {
			t.Errorf("Decode(variant %q) changed the value to %v", name, e)
		}
	}
}
