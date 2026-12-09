// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package json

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
	Leaf(int)
	Pair(*enumNode, *enumNode)
	Boxed(enumBox)
	Inner(enumShape)
	List([]enumShape)
}

type enumResult[T any] enum {
	Ok(T)
	Err(string)
}

type enumHolder struct {
	S   enumShape
	O   Option[int]
	E   Option[string] `json:",omitempty"`
	P   *enumShape
	Res enumResult[int]
}

// enumCustom has its own methods, which win over the enum format.
type enumCustom enum {
	A
	B(int)
}

func (enumCustom) MarshalJSON() ([]byte, error) { return []byte(`"custom"`), nil }

func (c *enumCustom) UnmarshalJSON([]byte) error {
	*c = enumCustom_B(42)
	return nil
}

func TestEnumMarshal(t *testing.T) {
	sq := enumShape_Rect(1, 1)
	tests := []struct {
		in   any
		want string
	}{
		{enumShape_Point(), `"Point"`},
		{enumShape_Circle(2), `{"Circle":2}`},
		{enumShape_Rect(3, 4), `{"Rect":[3,4]}`},
		{&sq, `{"Rect":[1,1]}`},
		{enumNode_Leaf(1), `{"Leaf":1}`},
		{enumNode_Pair(nil, nil), `{"Pair":[null,null]}`},
		{enumNode_Boxed(enumBox{N: 7}), `{"Boxed":{"N":7}}`},
		{enumNode_Inner(enumShape_Point()), `{"Inner":"Point"}`},
		{enumNode_List([]enumShape{enumShape_Point(), enumShape_Circle(1)}), `{"List":["Point",{"Circle":1}]}`},
		{enumResult_Ok(5), `{"Ok":5}`},
		{enumResult_Err[int]("bad"), `{"Err":"bad"}`},
		{Option[int]{}, `null`},
		{Some(5), `5`},
		{Some("x"), `"x"`},
		{Some(Some(5)), `5`},
		{Some(enumShape_Circle(2)), `{"Circle":2}`},
		{[]Option[int]{Some(1), {}}, `[1,null]`},
		{enumHolder{}, `{"S":"Point","O":null,"P":null,"Res":{"Ok":0}}`},
		{enumHolder{E: Some("e")}, `{"S":"Point","O":null,"E":"e","P":null,"Res":{"Ok":0}}`},
		{enumCustom_A(), `"custom"`},
		{struct{ C enumCustom }{}, `{"C":"custom"}`},
	}
	for _, tt := range tests {
		got, err := Marshal(tt.in)
		if err != nil {
			t.Errorf("Marshal(%v): %v", tt.in, err)
			continue
		}
		if string(got) != tt.want {
			t.Errorf("Marshal(%v) = %s, want %s", tt.in, got, tt.want)
		}
	}
}

func TestEnumMarshalNullSome(t *testing.T) {
	var np *int
	npp := &np // a non-nil pointer whose pointee is nil
	for _, in := range []any{Some(np), Some(npp), Some(Option[int]{}), Some([]int(nil))} {
		_, err := Marshal(in)
		if err == nil || !strings.Contains(err.Error(), "Some value encodes as null") {
			t.Errorf("Marshal(%v) error = %v, want Some value encodes as null", in, err)
		}
	}
}

type enumCycle struct{ Next Option[*enumCycle] }

func TestEnumMarshalCycle(t *testing.T) {
	n := &enumCycle{}
	n.Next = Some(n)
	if _, err := Marshal(n); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("Marshal(cycle) error = %v, want a cycle error", err)
	}
}

func TestEnumRoundTrip(t *testing.T) {
	leaf := enumNode_Leaf(3)
	values := []any{
		enumShape_Point(),
		enumShape_Circle(2.5),
		enumShape_Rect(3, 4),
		enumNode_Pair(&leaf, nil),
		enumNode_Boxed(enumBox{N: 7}),
		enumNode_Inner(enumShape_Rect(1, 2)),
		enumNode_List([]enumShape{enumShape_Point(), enumShape_Circle(1)}),
		enumResult_Ok(5),
		enumResult_Err[int]("bad"),
		Option[int]{},
		Some(5),
		Some(Some(5)),
		Some(enumShape_Circle(2)),
		enumHolder{S: enumShape_Circle(1), O: Some(2), E: Some("e"), P: &[]enumShape{enumShape_Point()}[0], Res: enumResult_Err[int]("x")},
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
		if !reflect.DeepEqual(out.Elem().Interface(), in) {
			t.Errorf("round trip of %v through %s = %v", in, data, out.Elem().Interface())
		}
	}
}

func TestEnumUnmarshalNull(t *testing.T) {
	s := enumShape_Circle(1)
	if err := Unmarshal([]byte(`null`), &s); err != nil || s != enumShape_Circle(1) {
		t.Errorf("null into enum: %v, %v; want unchanged", s, err)
	}
	o := Some(1)
	if err := Unmarshal([]byte(`null`), &o); err != nil || o != (Option[int]{}) {
		t.Errorf("null into Option: %v, %v; want None", o, err)
	}
	p := &s
	if err := Unmarshal([]byte(`null`), &p); err != nil || p != nil {
		t.Errorf("null into *enum: %v, %v; want nil", p, err)
	}
}

func TestEnumUnmarshalCustom(t *testing.T) {
	var c enumCustom
	if err := Unmarshal([]byte(`"A"`), &c); err != nil || c != enumCustom_B(42) {
		t.Errorf("Unmarshal into enumCustom = %v, %v; want B(42) from UnmarshalJSON", c, err)
	}
}

func TestEnumUnmarshalErrors(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{`"Square"`, `unknown variant "Square"`},
		{`{"Square":1}`, `unknown variant "Square"`},
		{`"Circle"`, `has 1 payloads`},
		{`{"Point":null}`, `has no payload`},
		{`{"Rect":[1]}`, `has 2 payloads; got 1`},
		{`{"Rect":[1,2,3]}`, `has 2 payloads; got 3`},
		{`{"Rect":1}`, `has 2 payloads; want a JSON array`},
		{`{"Circle":"x"}`, `of type float64`},
		{`{}`, `exactly one key`},
		{`{"Circle":1,"Point":null}`, `exactly one key`},
		{`[1]`, `cannot unmarshal array into Go value of type json.enumShape`},
		{`1`, `cannot unmarshal number into Go value of type json.enumShape`},
		{`true`, `cannot unmarshal bool into Go value of type json.enumShape`},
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

	var o Option[int]
	if err := Unmarshal([]byte(`"x"`), &o); err == nil || o != (Option[int]{}) {
		t.Errorf(`Unmarshal("x") into Option[int] = %v, %v; want error and None`, o, err)
	}
}

func TestEnumUnmarshalOptions(t *testing.T) {
	dec := NewDecoder(strings.NewReader(`{"Boxed":{"N":1,"X":2}}`))
	dec.DisallowUnknownFields()
	var n enumNode
	if err := dec.Decode(&n); err == nil || !strings.Contains(err.Error(), `unknown field "X"`) {
		t.Errorf("Decode with DisallowUnknownFields error = %v, want unknown field", err)
	}

	dec = NewDecoder(strings.NewReader(`{"Ok":1.5}`))
	dec.UseNumber()
	var r enumResult[any]
	if err := dec.Decode(&r); err != nil || r != enumResult_Ok[any](Number("1.5")) {
		t.Errorf("Decode with UseNumber = %v, %v; want Ok(1.5) as Number", r, err)
	}
}

type enumTagged struct {
	A  enumShape          `json:",adjacent"`
	P  *enumShape         `json:",adjacent,omitempty"`
	N  enumNode           `json:",adjacent"`
	O  Option[*int]       `json:",adjacent"`
	Nl Option[*int]       `json:",nullable,omitempty"`
	R  enumResult[string] `json:",adjacent"`
}

func TestEnumTagOptions(t *testing.T) {
	var np *int
	one := 1
	tests := []struct {
		in   enumTagged
		want string
	}{
		{enumTagged{}, `{"A":{"tag":"Point"},"N":{"tag":"Leaf","value":0},"O":{"tag":"None"},"R":{"tag":"Ok","value":""}}`},
		{
			enumTagged{
				A:  enumShape_Rect(3, 4),
				P:  &[]enumShape{enumShape_Circle(2)}[0],
				N:  enumNode_Inner(enumShape_Circle(1)), // the payload keeps the default format
				O:  Some(np),
				Nl: Some(&one),
				R:  enumResult_Err[string]("x"),
			},
			`{"A":{"tag":"Rect","value":[3,4]},"P":{"tag":"Circle","value":2},"N":{"tag":"Inner","value":{"Circle":1}},"O":{"tag":"Some","value":null},"Nl":1,"R":{"tag":"Err","value":"x"}}`,
		},
	}
	for _, tt := range tests {
		got, err := Marshal(tt.in)
		if err != nil || string(got) != tt.want {
			t.Errorf("Marshal(%v) = %s, %v; want %s", tt.in, got, err, tt.want)
			continue
		}
		var out enumTagged
		if err := Unmarshal(got, &out); err != nil || !reflect.DeepEqual(out, tt.in) {
			t.Errorf("Unmarshal(%s) = %v, %v; want %v", got, out, err, tt.in)
		}
	}

	// nullable writes a null Some as null, which decodes as None.
	got, err := Marshal(struct {
		O Option[*int] `json:",nullable"`
	}{Some(np)})
	if err != nil || string(got) != `{"O":null}` {
		t.Errorf("Marshal(nullable Some(nil)) = %s, %v; want {\"O\":null}", got, err)
	}

	// A type's own method wins over the option.
	got, err = Marshal(struct {
		C enumCustom `json:",adjacent"`
	}{})
	if err != nil || string(got) != `{"C":"custom"}` {
		t.Errorf("Marshal(adjacent enumCustom) = %s, %v; want {\"C\":\"custom\"}", got, err)
	}

	// Member order does not matter.
	var s struct {
		A enumShape `json:",adjacent"`
	}
	if err := Unmarshal([]byte(`{"A":{"value":[1,2],"tag":"Rect"}}`), &s); err != nil || s.A != enumShape_Rect(1, 2) {
		t.Errorf("Unmarshal(value first) = %v, %v; want Rect(1, 2)", s.A, err)
	}
}

// A tag option on a field that is not an enum is ignored, as encoding/json
// ignores any unknown option.
func TestEnumTagOptionIgnoredOnNonEnum(t *testing.T) {
	type T struct {
		N string      `json:"n,nullable"`
		I int         `json:",adjacent"`
		L []enumShape `json:",adjacent"`
	}
	got, err := Marshal(T{N: "a", I: 1})
	if err != nil || string(got) != `{"n":"a","I":1,"L":null}` {
		t.Fatalf("Marshal = %s, %v", got, err)
	}
	var v T
	if err := Unmarshal(got, &v); err != nil || v.N != "a" || v.I != 1 {
		t.Fatalf("Unmarshal = %+v, %v", v, err)
	}
}

func TestEnumTagOptionErrors(t *testing.T) {
	for _, in := range []any{
		struct {
			S enumShape `json:",nullable"`
		}{},
		struct {
			O Option[int] `json:",adjacent,nullable"`
		}{},
	} {
		if _, err := Marshal(in); err == nil {
			t.Errorf("Marshal(%T) succeeded, want an error", in)
		}
	}

	tests := []struct {
		in, want string
	}{
		{`{"A":"Point"}`, `want an object`},
		{`{"A":{}}`, `missing member "tag"`},
		{`{"A":{"tag":"Square"}}`, `unknown variant "Square"`},
		{`{"A":{"tag":1}}`, `member "tag" must be a string`},
		{`{"A":{"tag":"Point","value":1}}`, `has no payload`},
		{`{"A":{"tag":"Circle"}}`, `missing "value"`},
		{`{"A":{"tag":"Rect","value":1}}`, `want a JSON array`},
		{`{"A":{"tag":"Circle","value":1,"x":2}}`, `unknown member "x"`},
	}
	for _, tt := range tests {
		var s struct {
			A enumShape `json:",adjacent"`
		}
		s.A = enumShape_Circle(9)
		err := Unmarshal([]byte(tt.in), &s)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("Unmarshal(%s) error = %v, want %q", tt.in, err, tt.want)
		}
		if s.A != enumShape_Circle(9) {
			t.Errorf("Unmarshal(%s) changed the value to %v", tt.in, s.A)
		}
	}
}

// enumPtrMarshal has a pointer-receiver MarshalJSON, which both engines must
// use: the enum marshaler makes the payload addressable before encoding it.
type enumPtrMarshal int

func (p *enumPtrMarshal) MarshalJSON() ([]byte, error) { return []byte(`"ptr"`), nil }

type enumPtrPayload enum {
	V(enumPtrMarshal)
}

func TestEnumPayloadPtrReceiver(t *testing.T) {
	got, err := Marshal(enumPtrPayload_V(0))
	if err != nil || string(got) != `{"V":"ptr"}` {
		t.Errorf("Marshal = %s, %v; want {\"V\":\"ptr\"}", got, err)
	}
}

// TestEnumDecodeErrorOffset checks that a payload decode error reports the
// same document offset as the same value decoded into a plain struct, and a
// field name.
func TestEnumDecodeErrorOffset(t *testing.T) {
	type plain struct {
		Circle float64
		Rect   [2]float64
	}
	for _, in := range []string{`{"Circle":"x"}`, `{"Rect":[1,"y"]}`} {
		var e enumShape
		ee, ok := Unmarshal([]byte(in), &e).(*UnmarshalTypeError)
		if !ok {
			t.Errorf("Unmarshal(%s) error is not *UnmarshalTypeError", in)
			continue
		}
		var p plain
		pe, ok := Unmarshal([]byte(in), &p).(*UnmarshalTypeError)
		if !ok {
			t.Errorf("plain Unmarshal(%s) error is not *UnmarshalTypeError", in)
			continue
		}
		if ee.Offset != pe.Offset || ee.Field == "" {
			t.Errorf("Unmarshal(%s) = Offset %d Field %q, want Offset %d and a field", in, ee.Offset, ee.Field, pe.Offset)
		}
	}
}

// TestEnumDecodeErrorOffsetNested checks that the offset is not rebased twice
// when the bad payload is itself an enum.
func TestEnumDecodeErrorOffsetNested(t *testing.T) {
	type inner struct{ Circle float64 }
	type plain struct{ Inner inner }
	const in = `{"Inner":{"Circle":"x"}}`
	var e enumNode
	ee, ok := Unmarshal([]byte(in), &e).(*UnmarshalTypeError)
	if !ok {
		t.Fatalf("Unmarshal(%s) error is not *UnmarshalTypeError", in)
	}
	var p plain
	pe, ok := Unmarshal([]byte(in), &p).(*UnmarshalTypeError)
	if !ok {
		t.Fatalf("plain Unmarshal(%s) error is not *UnmarshalTypeError", in)
	}
	if ee.Offset != pe.Offset {
		t.Errorf("nested enum Offset %d, plain struct Offset %d", ee.Offset, pe.Offset)
	}
}

// TestEnumStringTagNull checks that a ,string enum value that starts with n
// but is not null is an error, not a silent no-op.
func TestEnumStringTagNull(t *testing.T) {
	var s struct {
		S enumShape `json:",string"`
	}
	if err := Unmarshal([]byte(`{"S":"nope"}`), &s); err == nil {
		t.Errorf("Unmarshal of ,string enum value \"nope\" returned nil error")
	}
}

// TestEnumRejectsExtras checks that an enum value with more members or
// payloads than the variant has is rejected before those extras are buffered.
func TestEnumRejectsExtras(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{`{"Circle":2,"a":1}`, "exactly one key"},
		{`{"Rect":[3,4,5]}`, "has 2 payloads; got 3"},
	} {
		var e enumShape
		if err := Unmarshal([]byte(tt.in), &e); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("Unmarshal(%s) error = %v, want %q", tt.in, err, tt.want)
		}
	}
	var s struct {
		S enumShape `json:",adjacent"`
	}
	if err := Unmarshal([]byte(`{"S":{"tag":"Circle","value":2,"x":1}}`), &s); err == nil || !strings.Contains(err.Error(), `unknown member "x"`) {
		t.Errorf("adjacent extra member error = %v, want unknown member x", err)
	}
}

// TestEnumUnchangedOnError checks that a failed decode leaves the target as it
// was, including when a later payload of a multi-payload variant fails.
func TestEnumUnchangedOnError(t *testing.T) {
	orig := enumShape_Rect(3, 4)
	for _, in := range []string{
		`{"Nope":1}`,           // unknown variant
		`{"Rect":[3]}`,         // wrong payload count
		`{"Rect":[3,4],"x":1}`, // extra member
		`{"Rect":[3,"y"]}`,     // slot 0 valid, slot 1 bad
		`{"Circle":2,"x":1}`,   // extra member on a one-payload variant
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

// TestEnumOptionOmitEmpty checks the precomputed Option bit used by omitempty:
// a None Option is empty, a Some(0) is not, and a pointer to an Option must
// not be treated as an Option itself.
func TestEnumOptionOmitEmpty(t *testing.T) {
	tests := []struct {
		in   any
		want string
	}{
		{struct {
			O Option[int] `json:",omitempty"`
		}{}, `{}`},
		{struct {
			O Option[int] `json:",omitempty"`
		}{O: Some(0)}, `{"O":0}`},
		{struct {
			P *Option[int] `json:",omitempty"`
		}{}, `{}`},
		{struct {
			P *Option[int] `json:",omitempty"`
		}{P: new(Option[int])}, `{"P":null}`},
	}
	for _, tt := range tests {
		got, err := Marshal(tt.in)
		if err != nil || string(got) != tt.want {
			t.Errorf("Marshal(%v) = %s, %v; want %s", tt.in, got, err, tt.want)
		}
	}
}

type enumUnicode enum {
	Größe(int)
	Leer
}

func TestEnumUnicodeVariant(t *testing.T) {
	got, err := Marshal(enumUnicode_Größe(3))
	if err != nil || string(got) != `{"Größe":3}` {
		t.Fatalf("Marshal = %s, %v", got, err)
	}
	var v enumUnicode
	if err := Unmarshal(got, &v); err != nil || v != enumUnicode_Größe(3) {
		t.Fatalf("Unmarshal = %v, %v", v, err)
	}
}

// An adjacent member given twice is an error: decoding the value again for
// each repeat would be exponential in the nesting depth.
func TestEnumAdjacentDuplicateMember(t *testing.T) {
	for _, in := range []string{
		`{"S":{"tag":"Circle","value":2,"value":3}}`,
		`{"S":{"tag":"Circle","tag":"Point","value":2}}`,
	} {
		var s struct {
			S enumShape `json:",adjacent"`
		}
		if err := Unmarshal([]byte(in), &s); err == nil || !strings.Contains(err.Error(), "duplicate member") {
			t.Errorf("Unmarshal(%s) error = %v, want duplicate member", in, err)
		}
		if s.S != (enumShape{}) {
			t.Errorf("Unmarshal(%s) changed the value to %v", in, s.S)
		}
	}
}

type enumLink struct {
	E enumChain `json:",adjacent"`
}

type enumChain enum {
	Next(*enumLink)
	Stop
}

// A "value" before its "tag" may nest only so deeply; a "tag" first has no
// such bound.
func TestEnumAdjacentDeferredDepth(t *testing.T) {
	valueFirst := func(n int) string {
		return `{"E":` + strings.Repeat(`{"value":{"E":`, n) + `{"tag":"Stop"}` + strings.Repeat(`},"tag":"Next"}`, n) + `}`
	}
	tagFirst := `{"E":` + strings.Repeat(`{"tag":"Next","value":{"E":`, 2000) + `{"tag":"Stop"}` + strings.Repeat(`}}`, 2000) + `}`
	for _, in := range []string{valueFirst(32), tagFirst} {
		if err := Unmarshal([]byte(in), new(enumLink)); err != nil {
			t.Errorf("Unmarshal(%.60s...) = %v", in, err)
		}
	}
	err := Unmarshal([]byte(valueFirst(33)), new(enumLink))
	if err == nil || !strings.Contains(err.Error(), "nested more than 32 deep") {
		t.Errorf("Unmarshal of 33 nested values before tags = %v, want a depth error", err)
	}
}

// A type error inside an enum leaves the decoder in step: what follows the
// enum is still decoded.
func TestEnumErrorThenContinue(t *testing.T) {
	for _, bad := range []string{`{"Circle":"x"}`, `{"Rect":[1,"y"]}`, `{"Rect":[1,2,3]}`, `{"Nope":[1]}`, `{"Circle":1,"x":2}`} {
		var v struct {
			L []enumShape
			Z int
		}
		err := Unmarshal([]byte(`{"L":[`+bad+`,{"Circle":2}],"Z":7}`), &v)
		if err == nil || v.Z != 7 || len(v.L) != 2 || v.L[1] != enumShape_Circle(2) {
			t.Errorf("after %s: %v, Z=%d, error %v", bad, v.L, v.Z, err)
		}
	}
	for _, bad := range []string{`{"tag":"Circle","value":"x","q":1}`, `{"tag":"Nope","value":[1]}`, `{"value":"x","tag":"Circle"}`, `[1]`} {
		var v struct {
			A enumShape `json:",adjacent"`
			Z int
		}
		err := Unmarshal([]byte(`{"A":`+bad+`,"Z":7}`), &v)
		if err == nil || v.Z != 7 || v.A != (enumShape{}) {
			t.Errorf("after %s: %v, Z=%d, error %v", bad, v.A, v.Z, err)
		}
	}
}
