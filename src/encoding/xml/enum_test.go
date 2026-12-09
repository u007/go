// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xml

import (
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
	Leaf(*int)
	Boxed(enumBox)
	Inner(enumShape)
	List([]enumShape)
	Bytes([]byte)
	Maybe(Option[int])
}

type enumCustom enum {
	A
	B(int)
}

func (enumCustom) MarshalXML(e *Encoder, start StartElement) error {
	return e.EncodeElement("custom", start)
}

func (c *enumCustom) UnmarshalXML(d *Decoder, start StartElement) error {
	*c = enumCustom_B(42)
	return d.Skip()
}

type enumHolder struct {
	S enumShape
	N enumNode
	O Option[int]
	P Option[*enumBox]
	C enumCustom
}

func TestEnumMarshal(t *testing.T) {
	one := 1
	tests := []struct {
		in   any
		want string
	}{
		{enumShape_Point(), `<enumShape><Point></Point></enumShape>`},
		{enumShape_Circle(2), `<enumShape><Circle>2</Circle></enumShape>`},
		{enumShape_Rect(3, 4), `<enumShape><Rect><_0>3</_0><_1>4</_1></Rect></enumShape>`},
		{enumNode_Leaf(nil), `<enumNode><Leaf></Leaf></enumNode>`},
		{enumNode_Leaf(&one), `<enumNode><Leaf><_0>1</_0></Leaf></enumNode>`},
		{enumNode_Boxed(enumBox{N: 7}), `<enumNode><Boxed><N>7</N></Boxed></enumNode>`},
		{enumNode_Inner(enumShape_Point()), `<enumNode><Inner><Point></Point></Inner></enumNode>`},
		{enumNode_List(nil), `<enumNode><List></List></enumNode>`},
		{enumNode_List([]enumShape{enumShape_Point(), enumShape_Circle(1)}), `<enumNode><List><_0><Point></Point></_0><_0><Circle>1</Circle></_0></List></enumNode>`},
		{enumNode_Bytes([]byte("hi")), `<enumNode><Bytes>hi</Bytes></enumNode>`},
		{enumNode_Maybe(Option[int]{}), `<enumNode><Maybe></Maybe></enumNode>`},
		{enumNode_Maybe(Some(2)), `<enumNode><Maybe><_0>2</_0></Maybe></enumNode>`},
		{Some(5), `<int>5</int>`},
		{enumHolder{}, `<enumHolder><S><Point></Point></S><N><Leaf></Leaf></N><C>custom</C></enumHolder>`},
		{enumHolder{O: Some(3), P: Some(&enumBox{N: 1})}, `<enumHolder><S><Point></Point></S><N><Leaf></Leaf></N><O>3</O><P><N>1</N></P><C>custom</C></enumHolder>`},
	}
	for _, tt := range tests {
		got, err := Marshal(tt.in)
		if err != nil || string(got) != tt.want {
			t.Errorf("Marshal(%v) = %s, %v; want %s", tt.in, got, err, tt.want)
		}
	}
}

type enumNamed struct {
	XMLName Name `xml:"box"`
	N       int
}

type enumWithNamed enum {
	Named(enumNamed)
	NamedList([]enumNamed)
}

func TestEnumMarshalErrors(t *testing.T) {
	var np *int
	for _, in := range []any{
		Some(np),
		Some(Option[int]{}),
		Some([]int{1, 2}),
		struct{ O Option[[]int] }{Some([]int(nil))},
		enumWithNamed_Named(enumNamed{N: 1}),
		enumWithNamed_NamedList([]enumNamed{{N: 1}}),
		struct {
			S enumShape `xml:",attr"`
		}{},
		struct {
			S enumShape `xml:",chardata"`
		}{},
	} {
		if got, err := Marshal(in); err == nil {
			t.Errorf("Marshal(%v) = %s, want an error", in, got)
		}
	}
}

func TestEnumRoundTrip(t *testing.T) {
	one := 1
	values := []any{
		enumShape_Point(),
		enumShape_Circle(2.5),
		enumShape_Rect(3, 4),
		enumNode_Leaf(nil),
		enumNode_Leaf(&one),
		enumNode_Boxed(enumBox{N: 7}),
		enumNode_Inner(enumShape_Rect(1, 2)),
		enumNode_List(nil),
		enumNode_List([]enumShape{enumShape_Point(), enumShape_Circle(1)}),
		enumNode_Bytes([]byte("hi")),
		enumNode_Maybe(Option[int]{}),
		enumNode_Maybe(Some(2)),
		enumHolder{S: enumShape_Circle(1), N: enumNode_Inner(enumShape_Point()), O: Some(2), P: Some(&enumBox{N: 1})},
	}
	for _, in := range values {
		data, err := Marshal(in)
		if err != nil {
			t.Errorf("Marshal(%v): %v", in, err)
			continue
		}
		out := reflect.New(reflect.TypeOf(in))
		if err := Unmarshal(data, out.Interface()); err != nil {
			t.Errorf("Unmarshal(%s): %v", data, err)
			continue
		}
		want := in
		if h, ok := in.(enumHolder); ok {
			h.C = enumCustom_B(42) // set by UnmarshalXML
			want = h
		}
		if !reflect.DeepEqual(out.Elem().Interface(), want) {
			t.Errorf("round trip of %v through %s = %v", in, data, out.Elem().Interface())
		}
	}
}

func TestEnumUnmarshalErrors(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{`<S></S>`, `has no variant element`},
		{`<S><Square></Square></S>`, `unknown variant <Square>`},
		{`<S><Point></Point><Point></Point></S>`, `more than one variant element`},
		{`<S>text</S>`, `has text`},
		{`<S><Rect><_2>1</_2></Rect></S>`, `unknown payload element <_2>`},
		{`<S><Rect><x>1</x></Rect></S>`, `unknown payload element <x>`},
		{`<S><Rect>1</Rect></S>`, `has text`},
		{`<S><Circle>x</Circle></S>`, `invalid syntax`},
	}
	for _, tt := range tests {
		s := enumShape_Circle(9)
		err := Unmarshal([]byte(tt.in), &s)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("Unmarshal(%s) error = %v, want %q", tt.in, err, tt.want)
		}
		if s != enumShape_Circle(9) {
			t.Errorf("Unmarshal(%s) changed the value to %v", tt.in, s)
		}
	}
}

// TestEnumUnmarshalUnchangedOnError checks that a failed decode leaves the
// target as it was, including when a later payload fails.
func TestEnumUnmarshalUnchangedOnError(t *testing.T) {
	orig := enumShape_Rect(3, 4)
	for _, in := range []string{
		`<enumShape><Nope></Nope></enumShape>`,
		`<enumShape><Rect><_0>3</_0><_1>x</_1></Rect></enumShape>`,
		`<enumShape><Circle>2</Circle><x></x></enumShape>`,
	} {
		e := orig
		if err := Unmarshal([]byte(in), &e); err == nil {
			t.Errorf("Unmarshal(%s) returned nil error", in)
		}
		if e != orig {
			t.Errorf("Unmarshal(%s) changed the value to %v", in, e)
		}
	}
}
