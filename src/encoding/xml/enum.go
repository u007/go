// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xml

import (
	"fmt"
	"internal/enumtag"
	"reflect"
	"strconv"
	"strings"
)

// A tagged enum value is an element that holds one child element, named
// after the variant:
//
//	Point            <Shape><Point></Point></Shape>
//	Circle(2)        <Shape><Circle>2</Circle></Shape>
//	Rect(3, 4)       <Shape><Rect><_0>3</_0><_1>4</_1></Rect></Shape>
//
// One payload is the content of the variant element when it always writes
// exactly one element: a basic type, []byte, a struct, or an enum other than
// Option. Other payloads (several, or a pointer, interface, slice, array, map
// or Option) are child elements _0, _1, ... in order, so a nil or empty
// payload does not hide the variant. A missing payload element decodes as
// the zero value.
//
// A payload element is named after its place, so a payload type (or slice or
// array element type) with a named XMLName field is an error.
//
// The predeclared Option[T] is written as its payload, like a *T: None writes
// nothing and Some(x) writes x. A Some whose payload writes nothing (a nil
// pointer or interface, or None) is an error, since it would decode as None.
// Option of a slice or array other than bytes is an error: it writes one
// element per item, and each element decodes as a new Some.
//
// The payload fields of an enum are unexported; enumtag.Field reads and
// writes them through their address.

// enumDirect reports whether the payloads of variant v of enum type t are the
// content of the variant element.
func enumDirect(t reflect.Type, v enumtag.Variant) bool {
	if v.N != 1 {
		return false
	}
	ft := t.Field(v.First).Type
	switch ft.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Chan, reflect.Func, reflect.UnsafePointer:
		return false
	case reflect.Slice, reflect.Array:
		return ft.Elem().Kind() == reflect.Uint8
	case reflect.Struct:
		return !enumtag.IsOption(ft)
	}
	return true
}

// marshalOption writes the Option value val like a pointer.
func (p *printer) marshalOption(val reflect.Value, finfo *fieldInfo, startTemplate *StartElement) error {
	if val.Field(0).Uint() == 0 {
		return nil
	}
	if !val.CanAddr() {
		c := reflect.New(val.Type()).Elem()
		c.Set(val)
		val = c
	}
	payload := enumtag.Field(val, 1)
	if k := payload.Kind(); (k == reflect.Slice || k == reflect.Array) && payload.Type().Elem().Kind() != reflect.Uint8 {
		return fmt.Errorf("xml: unsupported type %v: Option of a slice or array", val.Type())
	}
	if writesNothing(payload) {
		return fmt.Errorf("xml: Some value of type %v writes nothing; it would decode as None", val.Type())
	}
	return p.marshalValue(payload, finfo, startTemplate)
}

// writesNothing reports whether marshalValue writes nothing for v.
func writesNothing(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		return v.IsNil()
	case reflect.Struct:
		return enumtag.IsNone(v)
	}
	return false
}

// marshalEnum writes the variant element of the enum value val.
func (p *printer) marshalEnum(val reflect.Value, variants []enumtag.Variant) error {
	tag := int(val.Field(0).Uint())
	if tag >= len(variants) {
		return fmt.Errorf("xml: invalid enum tag %d of type %v", tag, val.Type())
	}
	if !val.CanAddr() {
		c := reflect.New(val.Type()).Elem()
		c.Set(val)
		val = c
	}
	v := variants[tag]
	for i := range v.N {
		t := val.Type().Field(v.First + i).Type
		if k := t.Kind(); k == reflect.Slice || k == reflect.Array {
			t = t.Elem()
		}
		if xmlname := lookupXMLName(t); xmlname != nil {
			return fmt.Errorf("xml: payload type %v of variant %s of %v has XMLName %q; enum payload elements are named after their place", t, v.Name, val.Type(), xmlname.name)
		}
	}
	start := StartElement{Name: Name{Local: v.Name}}
	if enumDirect(val.Type(), v) {
		return p.marshalValue(enumtag.Field(val, v.First), nil, &start)
	}
	if err := p.writeStart(&start); err != nil {
		return err
	}
	for i := range v.N {
		item := StartElement{Name: Name{Local: "_" + strconv.Itoa(i)}}
		if err := p.marshalValue(enumtag.Field(val, v.First+i), nil, &item); err != nil {
			return err
		}
	}
	return p.writeEnd(start.Name)
}

// unmarshalEnum reads the element start into the enum value val. The target
// is set only when the whole element decodes.
func (d *Decoder) unmarshalEnum(val reflect.Value, variants []enumtag.Variant, start *StartElement) error {
	t := val.Type()
	nv := reflect.New(t).Elem()
	setTag := func(tag int) { enumtag.Field(nv, 0).SetUint(uint64(tag)) }
	if enumtag.IsOption(t) {
		setTag(1)
		if err := d.unmarshal(enumtag.Field(nv, variants[1].First), start); err != nil {
			return err
		}
		val.Set(nv)
		return nil
	}

	tag := -1
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch tok := tok.(type) {
		case StartElement:
			if tag >= 0 {
				return UnmarshalError(fmt.Sprintf("enum element <%s> of type %v has more than one variant element", start.Name.Local, t))
			}
			for i, v := range variants {
				if v.Name == tok.Name.Local {
					tag = i
				}
			}
			if tag < 0 {
				return UnmarshalError(fmt.Sprintf("unknown variant <%s> of enum type %v", tok.Name.Local, t))
			}
			setTag(tag)
			if err := d.unmarshalVariant(nv, variants[tag], &tok); err != nil {
				return err
			}
		case EndElement:
			if tag < 0 {
				return UnmarshalError(fmt.Sprintf("enum element <%s> of type %v has no variant element", start.Name.Local, t))
			}
			val.Set(nv)
			return nil
		case CharData:
			if len(strings.TrimSpace(string(tok))) != 0 {
				return UnmarshalError(fmt.Sprintf("enum element <%s> of type %v has text; want one variant element", start.Name.Local, t))
			}
		}
	}
}

// unmarshalVariant reads the payloads of variant v from its element start
// into the enum value nv.
func (d *Decoder) unmarshalVariant(nv reflect.Value, v enumtag.Variant, start *StartElement) error {
	if v.N == 0 {
		return d.Skip()
	}
	if enumDirect(nv.Type(), v) {
		return d.unmarshal(enumtag.Field(nv, v.First), start)
	}
	for {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch tok := tok.(type) {
		case StartElement:
			i, err := strconv.Atoi(strings.TrimPrefix(tok.Name.Local, "_"))
			if !strings.HasPrefix(tok.Name.Local, "_") || err != nil || i < 0 || i >= v.N {
				return UnmarshalError(fmt.Sprintf("variant <%s> has %d payloads; unknown payload element <%s>", v.Name, v.N, tok.Name.Local))
			}
			if err := d.unmarshal(enumtag.Field(nv, v.First+i), &tok); err != nil {
				return err
			}
		case EndElement:
			return nil
		case CharData:
			if len(strings.TrimSpace(string(tok))) != 0 {
				return UnmarshalError(fmt.Sprintf("variant <%s> has text; want payload elements _0 to _%d", v.Name, v.N-1))
			}
		}
	}
}
