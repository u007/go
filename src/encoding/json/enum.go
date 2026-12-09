// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !goexperiment.jsonv2

package json

import (
	"bytes"
	"cmp"
	"fmt"
	"internal/enumtag"
	"reflect"
	"strconv"
	"strings"
	"sync"
)

// Tagged enums use the externally tagged format:
//
//	Point            "Point"
//	Circle(2)        {"Circle":2}
//	Rect(3, 4)       {"Rect":[3,4]}
//
// The predeclared Option[T] encodes as its payload: None is null and Some(x)
// is x. A Some whose payload encodes as null (Some(nil), Some(None)) is an
// error, since it would decode as None. The check looks at the value before
// it is written, so a payload whose own marshal method writes null is not
// caught.
//
// Two struct field tag options change this for one field of an enum type or
// a pointer to one:
//
//	adjacent   {"tag":"Point"}, {"tag":"Circle","value":2},
//	           {"tag":"Rect","value":[3,4]}; for any enum, Option too
//	nullable   an Option whose Some payload encodes as null writes null,
//	           which decodes as None
//
// The payload fields of an enum are unexported; enumtag.Field reads and
// writes them through their address.

// An enumType is the layout of an enum type.
type enumType struct {
	option   bool
	variants []enumtag.Variant // indexed by tag
}

var enumTypeCache sync.Map // map[reflect.Type]*enumType; nil for a non-enum struct

// enumTypeOf returns the layout of t, or nil if t is not an enum type.
func enumTypeOf(t reflect.Type) *enumType {
	if t.Kind() != reflect.Struct {
		return nil
	}
	if et, ok := enumTypeCache.Load(t); ok {
		return et.(*enumType)
	}
	var et *enumType
	if vs, ok := enumtag.Variants(t); ok {
		et = &enumType{option: enumtag.IsOption(t), variants: vs}
	}
	got, _ := enumTypeCache.LoadOrStore(t, et)
	return got.(*enumType)
}

const (
	enumAdjacent = "adjacent"
	enumNullable = "nullable"

	// maxEnumDeferred bounds how deeply adjacent values that precede their
	// tag may nest. Each is read again once its tag is known, so without a
	// bound the time grows with the depth times the size.
	maxEnumDeferred = 32
)

// enumTagOption returns the enum option in the struct field tag options
// opts, or "".
func enumTagOption(opts tagOptions) string {
	var found []string
	for _, o := range []string{enumAdjacent, enumNullable} {
		if opts.Contains(o) {
			found = append(found, o)
		}
	}
	return strings.Join(found, ",") // two options join into an invalid one
}

// enumFieldType reports an error if a struct field of type t, through
// pointers, takes the enum tag option format wrongly. A field that is not
// an enum ignores the option, as encoding/json ignores any unknown option.
func enumFieldType(t reflect.Type, format string) error {
	if format == "" {
		return nil
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	et := enumTypeOf(t)
	if et == nil {
		return nil
	}
	if format != enumAdjacent && (format != enumNullable || !et.option) {
		return fmt.Errorf("json: invalid use of ,%s struct tag on type %v", format, t)
	}
	return nil
}

// enumFieldEncoder returns the encoder of a struct field of type t with the
// enum tag option format. def is the encoder without the option.
func enumFieldEncoder(t reflect.Type, format string, def encoderFunc) encoderFunc {
	if err := enumFieldType(t, format); err != nil {
		return func(e *encodeState, v reflect.Value, opts encOpts) {
			e.error(&UnsupportedTypeError{t})
		}
	}
	for u := t; ; u = u.Elem() {
		if u.Kind() != reflect.Pointer {
			if enumTypeOf(u) == nil {
				return def // not an enum: the option is ignored
			}
			break
		}
	}
	if t.Kind() == reflect.Pointer {
		return ptrEncoder{enumFieldEncoder(t.Elem(), format, typeEncoder(t.Elem()))}.encode
	}
	if t.Implements(marshalerType) || reflect.PointerTo(t).Implements(marshalerType) ||
		t.Implements(textMarshalerType) || reflect.PointerTo(t).Implements(textMarshalerType) {
		return def // the type's own method wins
	}
	return newEnumEncoder(t, enumTypeOf(t), format)
}

type enumEncoder struct {
	et     *enumType
	format string          // enum tag option, or ""
	encs   [][]encoderFunc // per variant, per payload
}

func newEnumEncoder(t reflect.Type, et *enumType, format string) encoderFunc {
	ee := &enumEncoder{et: et, format: format, encs: make([][]encoderFunc, len(et.variants))}
	for i, v := range et.variants {
		for j := range v.N {
			ee.encs[i] = append(ee.encs[i], typeEncoder(t.Field(v.First+j).Type))
		}
	}
	return ee.encode
}

func (ee *enumEncoder) encode(e *encodeState, v reflect.Value, opts encOpts) {
	tag := int(v.Field(0).Uint())
	if tag >= len(ee.et.variants) {
		e.error(&UnsupportedValueError{v, fmt.Sprintf("invalid enum tag %d", tag)})
	}
	if !v.CanAddr() {
		c := reflect.New(v.Type()).Elem()
		c.Set(v)
		v = c
	}
	variant := ee.et.variants[tag]
	payload := func(i int) {
		ee.encs[tag][i](e, enumtag.Field(v, variant.First+i), opts)
	}
	// value writes the payloads: one as itself, more as an array.
	value := func() {
		if variant.N == 1 {
			payload(0)
			return
		}
		e.WriteByte('[')
		for i := range variant.N {
			if i > 0 {
				e.WriteByte(',')
			}
			payload(i)
		}
		e.WriteByte(']')
	}
	switch {
	case ee.format == enumAdjacent:
		e.WriteString(`{"tag":`)
		e.Write(appendString(e.AvailableBuffer(), variant.Name, opts.escapeHTML))
		if variant.N > 0 {
			e.WriteString(`,"value":`)
			value()
		}
		e.WriteByte('}')
	case ee.et.option && variant.N == 0:
		e.WriteString("null")
	case ee.et.option:
		if ee.format != enumNullable && encodesNull(enumtag.Field(v, variant.First)) {
			e.error(&UnsupportedValueError{v, "Some value encodes as null"})
		}
		payload(0)
	case variant.N == 0:
		e.Write(appendString(e.AvailableBuffer(), variant.Name, opts.escapeHTML))
	default:
		e.WriteByte('{')
		e.Write(appendString(e.AvailableBuffer(), variant.Name, opts.escapeHTML))
		e.WriteByte(':')
		value()
		e.WriteByte('}')
	}
}

// encodesNull reports whether the default encoding of v is null: a nil
// pointer, interface, map or slice, or an Option that is None.
func encodesNull(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Interface:
		return v.IsNil() || encodesNull(v.Elem())
	case reflect.Pointer:
		// Look through pointers: a nil at any depth encodes as null. A pointer
		// type can refer to itself, so stop after a bounded depth.
		for n := 0; n < 100; n++ {
			if v.IsNil() {
				return true
			}
			v = v.Elem()
			if v.Kind() != reflect.Pointer {
				return encodesNull(v)
			}
		}
		return false
	case reflect.Map, reflect.Slice:
		return v.IsNil()
	case reflect.Struct:
		if et := enumTypeOf(v.Type()); et != nil && et.option {
			return v.Field(0).Uint() == 0
		}
	}
	return false
}

// enumStore decodes the JSON literal item into v, an enum value of layout et
// reached through indirect, with the enum tag option format. base is the
// offset of item in d.data, or negative if item is not part of it.
func (d *decodeState) enumStore(et *enumType, item []byte, v reflect.Value, format string, base int) error {
	t := v.Type()
	if item[0] == 'n' {
		if !bytes.Equal(item, nullLiteral) {
			// A ,string value such as "nope" is not null; do not treat any
			// byte starting with n as one.
			d.saveError(fmt.Errorf("json: invalid use of ,string struct tag, trying to unmarshal %q into %v", item, t))
			return nil
		}
		if et.option {
			v.SetZero()
		}
		return nil // null is a no-op for other non-pointer values
	}
	if format == enumAdjacent {
		d.saveError(enumError(t, wantAdjacent))
		return nil
	}
	nv := reflect.New(t).Elem()
	if et.option {
		enumtag.Field(nv, 0).SetUint(1)
		f := enumtag.Field(nv, et.variants[1].First)
		perr, err := d.enumPayload(et, t, 1, 0, func() error {
			return d.literalStore(item, f, false, base)
		})
		d.enumFinish(v, nv, perr, err)
		return err
	}
	switch item[0] {
	case '"':
		name, ok := unquoteBytes(item)
		if !ok {
			d.saveError(enumError(t, "malformed string"))
			return nil
		}
		tag := et.byName(name)
		if tag < 0 {
			d.saveError(enumError(t, "unknown variant %q", name))
			return nil
		}
		if n := et.variants[tag].N; n != 0 {
			d.saveError(enumError(t, "variant %s has %d payloads; want {%q: ...}", name, n, name))
			return nil
		}
		enumtag.Field(nv, 0).SetUint(uint64(tag))
		v.Set(nv)
	case 't', 'f':
		d.saveError(&UnmarshalTypeError{Value: "bool", Type: t, Offset: int64(base)})
	default:
		d.saveError(&UnmarshalTypeError{Value: "number", Type: t, Offset: int64(base)})
	}
	return nil
}

// The enum decoders below read the value in place, in one pass: copying a
// payload and decoding the copy costs quadratic time and memory when enums
// nest. As elsewhere in this file, a value that fails to decode leaves the
// target unchanged.

// enumArray consumes the array whose '[' has been read into v, an enum value.
func (d *decodeState) enumArray(et *enumType, v reflect.Value, format string) error {
	switch {
	case format == enumAdjacent:
		d.saveError(enumError(v.Type(), wantAdjacent))
	case et.option:
		return d.enumSome(et, v, d.array)
	default:
		d.saveError(&UnmarshalTypeError{Value: "array", Type: v.Type(), Offset: int64(d.readIndex())})
	}
	d.skip()
	return nil
}

// enumObject consumes the object whose '{' has been read into v, an enum value.
func (d *decodeState) enumObject(et *enumType, v reflect.Value, format string) error {
	switch {
	case format == enumAdjacent:
		return d.enumAdjacentObject(et, v)
	case et.option:
		return d.enumSome(et, v, d.object)
	}
	// Externally tagged: {"Name": payload}.
	t := v.Type()
	nv := reflect.New(t).Elem()
	var verr, perr error // misuse of the format; failure of the payload
	seen := false
	n, err := d.enumMembers(func(name []byte) error {
		if seen {
			return d.value(reflect.Value{}) // a later member: only counted
		}
		seen = true
		tag := et.byName(name)
		switch {
		case tag < 0:
			verr = enumError(t, "unknown variant %q", name)
		case et.variants[tag].N == 0:
			verr = enumError(t, "variant %s has no payload; want %q", name, name)
		default:
			enumtag.Field(nv, 0).SetUint(uint64(tag))
			var err error
			verr, perr, err = d.enumPayloads(et, nv, tag)
			return err
		}
		return d.value(reflect.Value{})
	})
	if err != nil {
		return err
	}
	if n != 1 {
		verr = enumError(t, "object must have exactly one key, the variant name; got %d", n)
	}
	d.enumFinish(v, nv, cmp.Or(verr, perr), nil)
	return nil
}

// enumSome decodes the object or array that begins at the current position,
// with decode, as the payload of the Some variant of the Option v.
func (d *decodeState) enumSome(et *enumType, v reflect.Value, decode func(reflect.Value) error) error {
	t := v.Type()
	nv := reflect.New(t).Elem()
	enumtag.Field(nv, 0).SetUint(1)
	f := enumtag.Field(nv, et.variants[1].First)
	perr, err := d.enumPayload(et, t, 1, 0, func() error { return decode(f) })
	d.enumFinish(v, nv, perr, err)
	return err
}

// enumFinish sets v to nv, or saves the error that kept nv from being decoded.
func (d *decodeState) enumFinish(v, nv reflect.Value, failed, fatal error) {
	switch {
	case fatal != nil:
	case failed != nil:
		d.saveError(failed)
	default:
		v.Set(nv)
	}
}

// enumMembers reads the members of the object whose '{' has been read. For each
// it calls member with the key, positioned at the first byte of the value, which
// member must consume as value does. It returns the number of members.
func (d *decodeState) enumMembers(member func(key []byte) error) (int, error) {
	for n := 0; ; n++ {
		d.scanWhile(scanSkipSpace)
		if d.opcode == scanEndObject {
			return n, nil
		}
		start := d.readIndex()
		d.rescanLiteral()
		key, ok := unquoteBytes(d.data[start:d.readIndex()])
		if !ok {
			panic(phasePanicMsg)
		}
		if d.opcode == scanSkipSpace {
			d.scanWhile(scanSkipSpace)
		}
		if d.opcode != scanObjectKey {
			panic(phasePanicMsg)
		}
		d.scanWhile(scanSkipSpace)
		if err := member(key); err != nil {
			return n, err
		}
		if d.opcode == scanSkipSpace {
			d.scanWhile(scanSkipSpace)
		}
		if d.opcode == scanEndObject {
			return n + 1, nil
		}
		if d.opcode != scanObjectValue {
			panic(phasePanicMsg)
		}
	}
}

// enumPayloads consumes the value that holds the payloads of the variant tag,
// one as itself and more as an array, into nv. verr reports a value of the
// wrong shape, perr a payload that failed, and fatal an error that stops the
// whole decode.
func (d *decodeState) enumPayloads(et *enumType, nv reflect.Value, tag int) (verr, perr, fatal error) {
	t := nv.Type()
	variant := et.variants[tag]
	one := func(i int) {
		f := enumtag.Field(nv, variant.First+i)
		perr, fatal = d.enumPayload(et, t, tag, i, func() error { return d.value(f) })
	}
	if variant.N == 1 {
		one(0)
		return nil, perr, fatal
	}
	if d.opcode != scanBeginArray {
		verr = enumError(t, "variant %s has %d payloads; want a JSON array", variant.Name, variant.N)
		return verr, nil, d.value(reflect.Value{})
	}
	n := 0
	for {
		d.scanWhile(scanSkipSpace)
		if d.opcode == scanEndArray {
			break
		}
		if n < variant.N && perr == nil {
			one(n)
		} else {
			fatal = d.value(reflect.Value{})
		}
		if fatal != nil {
			return nil, nil, fatal
		}
		n++
		if d.opcode == scanSkipSpace {
			d.scanWhile(scanSkipSpace)
		}
		if d.opcode == scanEndArray {
			break
		}
		if d.opcode != scanArrayValue {
			panic(phasePanicMsg)
		}
	}
	d.scanNext() // past the ']', as value does
	if n != variant.N {
		verr = enumError(t, "variant %s has %d payloads; got %d", variant.Name, variant.N, n)
	}
	return verr, perr, nil
}

// enumPayload runs decode on payload i of the variant tag of the enum type t.
// The payload takes the default format and its own error context; its first
// error is returned as failed, naming the variant, instead of being saved.
func (d *decodeState) enumPayload(et *enumType, t reflect.Type, tag, i int, decode func() error) (failed, fatal error) {
	saved, context, format := d.savedError, d.errorContext, d.enumFmt
	d.savedError, d.errorContext, d.enumFmt = nil, nil, ""
	fatal = decode()
	failed = d.savedError
	d.savedError, d.errorContext, d.enumFmt = saved, context, format
	if te, ok := failed.(*UnmarshalTypeError); ok && te.Field == "" {
		te.Struct = t.Name()
		te.Field = et.variants[tag].Name
		if et.variants[tag].N > 1 {
			te.Field += "." + strconv.Itoa(i)
		}
	}
	return failed, fatal
}

// enumAdjacentObject consumes the object whose '{' has been read, of the form
// {"tag": ..., "value": ...}, into v.
func (d *decodeState) enumAdjacentObject(et *enumType, v reflect.Value) error {
	t := v.Type()
	nv := reflect.New(t).Elem()
	var (
		merr, terr, verr, perr error // of the members, the tag, the value shape, a payload
		hasTag, hasValue, done bool
		tag                    = -1
		start, end             int // of a "value" that precedes "tag"
	)
	_, err := d.enumMembers(func(key []byte) error {
		switch {
		case string(key) == "tag" && !hasTag:
			hasTag = true
			if d.opcode != scanBeginLiteral || d.data[d.readIndex()] != '"' {
				terr = enumError(t, `member "tag" must be a string`)
				break
			}
			from := d.readIndex()
			d.rescanLiteral()
			name, ok := unquoteBytes(d.data[from:d.readIndex()])
			if !ok {
				panic(phasePanicMsg)
			}
			if tag = et.byName(name); tag < 0 {
				terr = enumError(t, "unknown variant %q", name)
			}
			return nil
		case string(key) == "value" && !hasValue:
			hasValue = true
			if tag >= 0 && et.variants[tag].N != 0 {
				done = true
				enumtag.Field(nv, 0).SetUint(uint64(tag))
				var err error
				verr, perr, err = d.enumPayloads(et, nv, tag)
				return err
			}
			start = d.readIndex()
			err := d.skipUnscanned()
			end = d.readIndex()
			return err
		case merr == nil && (string(key) == "tag" || string(key) == "value"):
			// A repeated member would decode a nested payload twice per
			// level, which is exponential in the depth.
			merr = enumError(t, "duplicate member %q", key)
		case merr == nil:
			merr = enumError(t, `unknown member %q; want "tag" and "value"`, key)
		}
		return d.value(reflect.Value{})
	})
	if err != nil {
		return err
	}
	switch {
	case merr != nil:
	case !hasTag:
		merr = enumError(t, `missing member "tag"`)
	case terr != nil:
		merr = terr
	case et.variants[tag].N == 0 && hasValue:
		merr = enumError(t, `variant %s has no payload; want no "value"`, et.variants[tag].Name)
	case et.variants[tag].N != 0 && !hasValue:
		merr = enumError(t, `variant %s has %d payloads; missing "value"`, et.variants[tag].Name, et.variants[tag].N)
	case !done && hasValue && d.enumDeferred >= maxEnumDeferred:
		merr = enumError(t, `"value" before "tag" nested more than %d deep`, maxEnumDeferred)
	case !done:
		enumtag.Field(nv, 0).SetUint(uint64(tag))
		if hasValue {
			sub := decodeState{data: d.data[:end], off: start, useNumber: d.useNumber, disallowUnknownFields: d.disallowUnknownFields, enumDeferred: d.enumDeferred + 1}
			sub.scan.reset()
			sub.scanWhile(scanSkipSpace)
			verr, perr, err = sub.enumPayloads(et, nv, tag)
			if err != nil {
				return err
			}
		}
	}
	d.enumFinish(v, nv, cmp.Or(merr, verr, perr), nil)
	return nil
}

const wantAdjacent = `want an object {"tag": ..., "value": ...}`

// enumError returns the error of a JSON value that does not fit the enum type t.
func enumError(t reflect.Type, msg string, args ...any) error {
	return fmt.Errorf("json: %s for enum type %v", fmt.Sprintf(msg, args...), t)
}

// byName returns the tag of the variant name, or -1.
func (et *enumType) byName(name []byte) int {
	for tag, variant := range et.variants {
		if variant.Name == string(name) {
			return tag
		}
	}
	return -1
}

// skipUnscanned consumes a value as d.value(reflect.Value{}) does, but finds
// the end of an object or array by its brackets, which checkValid has already
// matched. The scanner then records none of its nesting, so skipping a deep
// value allocates nothing.
func (d *decodeState) skipUnscanned() error {
	if d.opcode != scanBeginObject && d.opcode != scanBeginArray {
		return d.value(reflect.Value{})
	}
	// The scanner accepts the closing bracket as that of an empty value.
	d.off = skipJSONValue(d.data, d.readIndex()) - 1
	d.scanNext()
	d.scanNext()
	return nil
}

// skipJSONValue returns the index just past the object or array at data[i].
func skipJSONValue(data []byte, i int) int {
	depth := 0
	for ; i < len(data); i++ {
		switch data[i] {
		case '"':
			for i++; i < len(data) && data[i] != '"'; i++ {
				if data[i] == '\\' {
					i++
				}
			}
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	panic(phasePanicMsg)
}
