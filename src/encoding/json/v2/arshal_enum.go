// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build goexperiment.jsonv2

package json

import (
	"errors"
	"fmt"
	"internal/enumtag"
	"reflect"
	"sync"

	"encoding/json/internal/jsonflags"
	"encoding/json/internal/jsonopts"
	"encoding/json/jsontext"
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
// Two struct field tag options change this for one field. They reach the
// enum marshalers as a format, so any other type rejects them:
//
//	adjacent   {"tag":"Point"}, {"tag":"Circle","value":2},
//	           {"tag":"Rect","value":[3,4]}; for any enum, Option too
//	nullable   an Option whose Some payload encodes as null writes null,
//	           which decodes as None
//
// The payload fields of an enum are unexported; enumtag.Field reads and
// writes them through their address.

const (
	enumAdjacent = "adjacent"
	enumNullable = "nullable"

	// maxEnumDeferred bounds how deeply adjacent values that precede their
	// tag may nest. Each is buffered and scanned again once its tag is known,
	// so without a bound the time grows with the depth times the size.
	maxEnumDeferred = 32
)

// usesFormat reports whether the field passes its format to its value. The
// v1 semantics ignore an enum option on a field that is not an enum, as they
// ignore any unknown option.
func (f *structField) usesFormat(flags jsonflags.Flags) bool {
	if f.format == "" {
		return false
	}
	if !f.enumFormat || !flags.Get(jsonflags.ReportErrorsWithLegacySemantics) {
		return true
	}
	t := f.typ
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	_, ok := enumtag.Variants(t)
	return ok
}

// enumFormat returns the enum format option in flags and format, or "" for
// none. ok is false for a format the enum type t does not accept.
func enumFormat(flags jsonflags.Flags, format string, option bool) (_ string, ok bool) {
	if !flags.Has(jsonflags.FormatTag) {
		return "", true
	}
	return format, format == enumAdjacent || format == enumNullable && option
}

func makeEnumMarshaler(t reflect.Type, variants []enumtag.Variant) *marshaler {
	option := enumtag.IsOption(t)
	var fnc marshaler
	var (
		once sync.Once
		fncs [][]*marshaler // per variant, per payload
	)
	init := func() {
		fncs = make([][]*marshaler, len(variants))
		for i, v := range variants {
			for j := range v.N {
				fncs[i] = append(fncs[i], lookupMarshaler(t.Field(v.First+j).Type))
			}
		}
	}
	fnc.fnc = func(enc *jsontext.Encoder, vm maybeAddressableValue, mo *jsonopts.Struct) error {
		format, ok := enumFormat(mo.Flags, mo.Format, option)
		if !ok {
			return newInvalidFormatError(enc, t)
		}
		once.Do(init)
		tag := int(vm.Field(0).Uint())
		if tag >= len(variants) {
			return newMarshalErrorBefore(enc, t, fmt.Errorf("invalid enum tag %d", tag))
		}
		v := vm.Value
		if !v.CanAddr() {
			c := reflect.New(t).Elem()
			c.Set(v)
			v = c
		}
		variant := variants[tag]
		// The format applies to this enum, not to its payloads.
		flags := mo.Flags
		mo.Flags.Clear(jsonflags.FormatTag)
		defer func() { mo.Flags = flags }()
		payload := func(i int) error {
			f := enumtag.Field(v, variant.First+i)
			marshal := fncs[tag][i].fnc
			if mo.Marshalers != nil {
				marshal, _ = mo.Marshalers.(*Marshalers).lookup(marshal, f.Type())
			}
			// The payload is addressable: v was made addressable above, so
			// like the v1 engine, call a pointer-receiver method if it has one.
			return marshal(enc, maybeAddressableValue{f, false}, mo)
		}
		// value writes the payloads: one as itself, more as an array.
		value := func() error {
			if variant.N == 1 {
				return payload(0)
			}
			if err := enc.WriteToken(jsontext.BeginArray); err != nil {
				return err
			}
			for i := range variant.N {
				if err := payload(i); err != nil {
					return err
				}
			}
			return enc.WriteToken(jsontext.EndArray)
		}

		switch {
		case format == enumAdjacent:
			if err := enc.WriteToken(jsontext.BeginObject); err != nil {
				return err
			}
			if err := enc.WriteToken(jsontext.String("tag")); err != nil {
				return err
			}
			if err := enc.WriteToken(jsontext.String(variant.Name)); err != nil {
				return err
			}
			if variant.N > 0 {
				if err := enc.WriteToken(jsontext.String("value")); err != nil {
					return err
				}
				if err := value(); err != nil {
					return err
				}
			}
			return enc.WriteToken(jsontext.EndObject)
		case option && variant.N == 0:
			return enc.WriteToken(jsontext.Null)
		case option:
			if format != enumNullable && encodesNull(enumtag.Field(v, variant.First), mo) {
				return newMarshalErrorBefore(enc, t, errors.New("Some value encodes as null"))
			}
			return payload(0)
		case variant.N == 0:
			return enc.WriteToken(jsontext.String(variant.Name))
		}
		if err := enc.WriteToken(jsontext.BeginObject); err != nil {
			return err
		}
		if err := enc.WriteToken(jsontext.String(variant.Name)); err != nil {
			return err
		}
		if err := value(); err != nil {
			return err
		}
		return enc.WriteToken(jsontext.EndObject)
	}
	return &fnc
}

func makeEnumUnmarshaler(t reflect.Type, variants []enumtag.Variant) *unmarshaler {
	option := enumtag.IsOption(t)
	var fnc unmarshaler
	var (
		once sync.Once
		fncs [][]*unmarshaler // per variant, per payload
	)
	init := func() {
		fncs = make([][]*unmarshaler, len(variants))
		for i, v := range variants {
			for j := range v.N {
				fncs[i] = append(fncs[i], lookupUnmarshaler(t.Field(v.First+j).Type))
			}
		}
	}
	byName := func(name string) int {
		for tag, v := range variants {
			if v.Name == name {
				return tag
			}
		}
		return -1
	}
	fnc.fnc = func(dec *jsontext.Decoder, va alwaysAddressableValue, uo *jsonopts.Struct) error {
		format, ok := enumFormat(uo.Flags, uo.Format, option)
		if !ok {
			return newInvalidFormatError(dec, t)
		}
		once.Do(init)
		// The format applies to this enum, not to its payloads.
		flags := uo.Flags
		uo.Flags.Clear(jsonflags.FormatTag)
		defer func() { uo.Flags = flags }()
		nv := reflect.New(t).Elem()
		setTag := func(tag int) { enumtag.Field(nv, 0).SetUint(uint64(tag)) }
		payload := func(dec *jsontext.Decoder, tag, i int) error {
			f := enumtag.Field(nv, variants[tag].First+i)
			unmarshal := fncs[tag][i].fnc
			if uo.Unmarshalers != nil {
				unmarshal, _ = uo.Unmarshalers.(*Unmarshalers).lookup(unmarshal, f.Type())
			}
			return unmarshal(dec, alwaysAddressableValue{f, true}, uo)
		}
		// The caller below skips what is left of the value after an error.
		fail := func(msg string, args ...any) error {
			return newUnmarshalErrorAfter(dec, t, fmt.Errorf(msg, args...))
		}
		// value reads the payloads of the variant tag from dec: one as
		// itself, more as an array.
		value := func(dec *jsontext.Decoder, tag int) error {
			name, n := variants[tag].Name, variants[tag].N
			if n == 1 {
				return payload(dec, tag, 0)
			}
			if dec.PeekKind() != '[' {
				return fail("variant %s has %d payloads; want a JSON array", name, n)
			}
			if _, err := dec.ReadToken(); err != nil {
				return err
			}
			got := 0
			for ; dec.PeekKind() != ']'; got++ {
				if got >= n {
					if err := dec.SkipValue(); err != nil {
						return err
					}
					continue
				}
				if err := payload(dec, tag, got); err != nil {
					return err
				}
			}
			if _, err := dec.ReadToken(); err != nil {
				return err
			}
			if got != n {
				return fail("variant %s has %d payloads; got %d", name, n, got)
			}
			return nil
		}

		// adjacent reads {"tag": name, "value": payloads} in any member order,
		// decoding the value in place when the tag precedes it.
		adjacent := func() error {
			if dec.PeekKind() != '{' {
				return fail(`want an object {"tag": ..., "value": ...}`)
			}
			if _, err := dec.ReadToken(); err != nil {
				return err
			}
			tag := -1
			var hasValue bool
			var deferred jsontext.Value // a "value" that precedes "tag"
			depth := export.Decoder(dec).EnumDeferred
			for dec.PeekKind() != '}' {
				tok, err := dec.ReadToken()
				if err != nil {
					return err
				}
				switch key := tok.String(); {
				case key == "tag" && tag < 0:
					if dec.PeekKind() != '"' {
						return fail(`member "tag" must be a string`)
					}
					tok, err := dec.ReadToken()
					if err != nil {
						return err
					}
					name := tok.String()
					if tag = byName(name); tag < 0 {
						return fail("unknown variant %q", name)
					}
				case key == "value" && !hasValue:
					hasValue = true
					switch {
					case tag < 0:
						if depth >= maxEnumDeferred {
							return fail(`"value" before "tag" nested more than %d deep`, maxEnumDeferred)
						}
						raw, err := dec.ReadValue()
						if err != nil {
							return err
						}
						// Inside a deferred value, dec reads the copy made at
						// the outermost level, which stays put.
						if depth == 0 {
							raw = raw.Clone()
						}
						deferred = raw
					case variants[tag].N == 0:
						return fail(`variant %s has no payload; want no "value"`, variants[tag].Name)
					default:
						setTag(tag)
						if err := value(dec, tag); err != nil {
							return err
						}
					}
				case key == "tag" || key == "value":
					return fail("duplicate member %q", key)
				default:
					return fail(`unknown member %q; want "tag" and "value"`, key)
				}
			}
			if _, err := dec.ReadToken(); err != nil {
				return err
			}
			if tag < 0 {
				return fail(`missing member "tag"`)
			}
			switch name, n := variants[tag].Name, variants[tag].N; {
			case n == 0 && hasValue:
				return fail(`variant %s has no payload; want no "value"`, name)
			case n != 0 && !hasValue:
				return fail(`variant %s has %d payloads; missing "value"`, name, n)
			}
			setTag(tag)
			if deferred != nil {
				sub := export.GetBufferedDecoder(deferred, uo)
				defer export.PutBufferedDecoder(sub)
				export.Decoder(sub).EnumDeferred = depth + 1
				if err := value(sub, tag); err != nil {
					return err
				}
			}
			va.Set(nv)
			return nil
		}
		decode := func() error {
			if dec.PeekKind() == 'n' {
				if _, err := dec.ReadToken(); err != nil {
					return err
				}
				if option || !uo.Flags.Get(jsonflags.MergeWithLegacySemantics) {
					va.SetZero()
				}
				return nil
			}
			if format == enumAdjacent {
				return adjacent()
			}
			if option {
				setTag(1)
				if err := payload(dec, 1, 0); err != nil {
					return err
				}
				va.Set(nv)
				return nil
			}

			switch dec.PeekKind() {
			case '"':
				tok, err := dec.ReadToken()
				if err != nil {
					return err
				}
				name := tok.String()
				tag := byName(name)
				if tag < 0 {
					return fail("unknown variant %q", name)
				}
				if n := variants[tag].N; n != 0 {
					return fail("variant %s has %d payloads; want {%q: ...}", name, n, name)
				}
				setTag(tag)
			case '{':
				if _, err := dec.ReadToken(); err != nil {
					return err
				}
				if dec.PeekKind() == '}' {
					return fail("object must have exactly one key, the variant name; got 0")
				}
				tok, err := dec.ReadToken()
				if err != nil {
					return err
				}
				name := tok.String()
				tag := byName(name)
				if tag < 0 {
					return fail("unknown variant %q", name)
				}
				setTag(tag)
				if variants[tag].N == 0 {
					return fail("variant %s has no payload; want %q", name, name)
				}
				if err := value(dec, tag); err != nil {
					return err
				}
				if dec.PeekKind() != '}' {
					return fail("object must have exactly one key, the variant name; got more")
				}
				if _, err := dec.ReadToken(); err != nil {
					return err
				}
			default:
				return newUnmarshalErrorBeforeWithSkipping(dec, t, nil)
			}
			va.Set(nv)
			return nil
		}
		xd := export.Decoder(dec)
		depth, length := xd.Tokens.DepthLength()
		err := decode()
		if err != nil && !isFatalError(err, uo.Flags) {
			// The v1 semantics go on after this error, so consume the value.
			if err := xd.SkipUntil(depth, length+1); err != nil {
				return err
			}
		}
		return err
	}
	return &fnc
}

// encodesNull reports whether the default marshaling of v with options mo is
// null: a nil pointer or interface, a nil map or slice when the options say so,
// or an Option that is None.
func encodesNull(v reflect.Value, mo *jsonopts.Struct) bool {
	switch v.Kind() {
	case reflect.Interface:
		return v.IsNil() || encodesNull(v.Elem(), mo)
	case reflect.Pointer:
		// Look through pointers: a nil at any depth encodes as null. A pointer
		// type can refer to itself, so stop after a bounded depth.
		for n := 0; n < 100; n++ {
			if v.IsNil() {
				return true
			}
			v = v.Elem()
			if v.Kind() != reflect.Pointer {
				return encodesNull(v, mo)
			}
		}
		return false
	case reflect.Map:
		return v.IsNil() && mo.Flags.Get(jsonflags.FormatNilMapAsNull)
	case reflect.Slice:
		return v.IsNil() && mo.Flags.Get(jsonflags.FormatNilSliceAsNull)
	case reflect.Struct:
		return enumtag.IsNone(v)
	}
	return false
}
