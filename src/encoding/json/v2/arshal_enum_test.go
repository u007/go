// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.jsonv2

package json

import (
	"strings"
	"testing"

	"encoding/json/jsontext"
)

type enumShapeV2 enum {
	Point
	Circle(float64)
	Rect(float64, float64)
}

type enumNodeV2 struct{ Next Option[*enumNodeV2] }

type enumOmitV2 struct {
	O Option[int] `json:",omitempty"`
	S enumShapeV2
}

func TestEnumV2(t *testing.T) {
	got, err := Marshal(enumOmitV2{S: enumShapeV2_Rect(3, 4)})
	if err != nil || string(got) != `{"S":{"Rect":[3,4]}}` {
		t.Errorf("Marshal = %s, %v; want {\"S\":{\"Rect\":[3,4]}}", got, err)
	}
	got, err = Marshal(enumOmitV2{O: Some(1)})
	if err != nil || string(got) != `{"O":1,"S":"Point"}` {
		t.Errorf("Marshal = %s, %v; want {\"O\":1,\"S\":\"Point\"}", got, err)
	}

	// In v2, null resets an enum to its zero value.
	s := enumShapeV2_Circle(1)
	if err := Unmarshal([]byte(`null`), &s); err != nil || s != enumShapeV2_Point() {
		t.Errorf("Unmarshal(null) = %v, %v; want Point", s, err)
	}
	if err := Unmarshal([]byte(`{"Circle":2}`), &s); err != nil || s != enumShapeV2_Circle(2) {
		t.Errorf("Unmarshal = %v, %v; want Circle(2)", s, err)
	}
	if err := Unmarshal([]byte(`{"Rect":[1,2,3]}`), &s); err == nil || !strings.Contains(err.Error(), "has 2 payloads; got 3") {
		t.Errorf("Unmarshal error = %v, want has 2 payloads; got 3", err)
	}
	var np *int
	if _, err := Marshal(Some(np)); err == nil || !strings.Contains(err.Error(), "Some value encodes as null") {
		t.Errorf("Marshal(Some(nil)) error = %v, want Some value encodes as null", err)
	}

	// A cycle through Some is reported, not a stack overflow.
	n := &enumNodeV2{}
	n.Next = Some(n)
	if _, err := Marshal(n); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("Marshal(cycle) error = %v, want a cycle error", err)
	}
}

func TestEnumV2TagOptions(t *testing.T) {
	type tagged struct {
		S enumShapeV2  `json:",adjacent"`
		O Option[*int] `json:",nullable"`
	}
	var np *int
	got, err := Marshal(tagged{S: enumShapeV2_Rect(3, 4), O: Some(np)})
	if want := `{"S":{"tag":"Rect","value":[3,4]},"O":null}`; err != nil || string(got) != want {
		t.Errorf("Marshal = %s, %v; want %s", got, err, want)
	}
	var out tagged
	if err := Unmarshal([]byte(`{"S":{"value":2,"tag":"Circle"}}`), &out); err != nil || out.S != enumShapeV2_Circle(2) {
		t.Errorf("Unmarshal = %v, %v; want Circle(2)", out.S, err)
	}
	if _, err := Marshal(struct {
		S enumShapeV2 `json:",adjacent,format:x"`
	}{}); err == nil || !strings.Contains(err.Error(), "more than one format tag option") {
		t.Errorf("Marshal with two formats error = %v, want more than one format tag option", err)
	}
}

func TestEnumV2SomeDeepNilPointer(t *testing.T) {
	var np *int
	npp := &np // a non-nil pointer whose pointee is nil
	if _, err := Marshal(Some(npp)); err == nil || !strings.Contains(err.Error(), "Some value encodes as null") {
		t.Errorf("Marshal(Some(**int nil inner)) error = %v, want Some value encodes as null", err)
	}
}

func TestEnumV2FormatLast(t *testing.T) {
	// An enum format is a format, so an option after it is an error.
	for _, tt := range []struct {
		name  string
		field any
	}{
		{"adjacent", struct {
			S enumShapeV2 `json:",adjacent,string"`
		}{}},
		{"nullable", struct {
			O Option[int] `json:",nullable,string"`
		}{}},
	} {
		if _, err := Marshal(tt.field); err == nil || !strings.Contains(err.Error(), "was not specified last") {
			t.Errorf("%s: Marshal error = %v, want format not specified last", tt.name, err)
		}
	}
}

type enumHopLink struct {
	E enumHopChain `json:",adjacent"`
}

type enumHopChain enum {
	Next(*enumHop)
	Stop
}

// enumHop decodes through its own method, which starts a nested unmarshal on
// the same decoder.
type enumHop struct{ L enumHopLink }

func (h *enumHop) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	return UnmarshalDecode(dec, &h.L)
}

// The bound on values that precede their tag holds across a nested unmarshal
// that a payload method starts.
func TestEnumV2DeferredDepthAcrossMethods(t *testing.T) {
	nested := func(n int) []byte {
		return []byte(`{"E":` + strings.Repeat(`{"value":{"E":`, n) + `{"tag":"Stop"}` + strings.Repeat(`},"tag":"Next"}`, n) + `}`)
	}
	if err := Unmarshal(nested(32), new(enumHopLink)); err != nil {
		t.Errorf("Unmarshal of 32 nested values before tags = %v", err)
	}
	err := Unmarshal(nested(33), new(enumHopLink))
	if err == nil || !strings.Contains(err.Error(), "nested more than 32 deep") {
		t.Errorf("Unmarshal of 33 nested values before tags = %v, want a depth error", err)
	}
}
