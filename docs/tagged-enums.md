# Tagged Enums (Go 1.28 prototype)

## Syntax

```go
type Shape enum {
	Circle(float64)
	Rectangle(float64, float64)
	Point            // unit variant (no payload)
}

type Option[T any] enum { // generic enums are supported
	Some(T)
	None
}
```

## `enum` is a context-sensitive soft keyword

`enum` introduces an enum type **only in a type-declaration position, immediately
followed by `{`**. Everywhere else it is an ordinary identifier, preserving Go 1
compatibility:

| Code | Meaning |
|---|---|
| `type Shape enum { ... }` | enum type |
| `var enum = 5` | variable named `enum` |
| `type enum struct{ x int }` | defined type named `enum` |
| `type T enum` | `T` with underlying type `enum` |
| `type Q enum.Bar` | qualified type name `enum.Bar` |
| `func f() enum { ... }` | result type `enum`, then function body |

The recognition lives in the type-specification parser (`typeSpecType` /
`parseTypeSpecType`) of both the compiler (`cmd/compile/internal/syntax`) and the
tooling (`go/parser`). It is deliberately **not** in general type parsing, because
`enum` followed by `{` is otherwise ambiguous with a function body.

## Lowering

An enum lowers to a struct — no SSA or backend changes:

```go
type Shape struct {
	_tag      uint8
	_Circle_0 float64
	_Rectangle_0 float64
	_Rectangle_1 float64
	// Point contributes no fields
}
```

Variant metadata is stored on `types2.Struct` / `go/types.Struct` (`EnumInfo`:
name, tag, payload types) and also encoded in the `_tag` field tag
(`go:enum:"Circle:1;Rectangle:2;Point:0"`: each variant with its number of
payload values). Export data carries the tag, and `NewStruct` rebuilds
`EnumInfo` from it, so an imported enum keeps its variants.

## Version gate

Both checkers require `go 1.28+`:

```
./main.go:3:10: enum type requires go1.28 or later (-lang was set to go1.27; check go.mod)
```

## Tooling

- `go/ast` — `EnumType` + `EnumVariant` nodes; `Walk` traverses them.
- `go/parser` — parses enum type declarations.
- `go/printer` / `gofmt` — formats enum variants (golden test: `src/cmd/gofmt/testdata/enum.*`).
- `go/types` — type-checks enums (used by `go vet` and IDEs).
- Vendored `x/tools` inspector — patched for the new nodes (see `TODO.md`).

## Constructors and tag constants

For every variant the compiler synthesizes

```go
func Shape_Circle(p0 float64) Shape { return Shape{_tag: 0, _Circle_0: p0} }
const _Shape_Circle uint8 = 0
```

plus generic forms for generic enums (`func Option_Some[T any](p0 T) Option[T]`),
so construction works across packages. `go/types` / `go vet` / gopls see
equivalent signature-only declarations through a tooling bridge (see `TODO.md`).

A call of a generic constructor takes missing type arguments from its target,
the type its result is assigned to, when that type is an instance of the same
enum: `var r Result[int] = Result_Err(err)`, `return Result_Err(err)` in a
function that returns `Result[int]`, an argument, a struct field, a slice
element or a map value, any assignment target (`s[i] = Result_Err(err)`), and
the other operand of a comparison (`r == Result_Err(err)`). Plain Go never
infers from the target; this applies only to the generated constructors
(`enumCtorTargs` in `enumwrite.go`), which are recognised by their reserved
name `Type_Variant`.

An argument of a generic function whose parameter type uses that function's
own type parameters (`func f[T any](x T, r Result[T])`) is checked after the
other arguments have inferred them: `f(1, Result_Err(err))`. This applies
only to a constructor call that cannot infer its type arguments from its own
arguments (`Result_Err(string)`, not `Result_Ok(T)`), so code that compiled
before is checked in the same order (`enumCtorCall` in `call.go`).

No target means no inference, and these still need `Result_Err[int](err)`:
`r := Result_Err(err)`, a target of another type such as `any`, `_ =`, a
comparison of two such constructor calls, and a generic function whose type
parameters only the constructor call could supply (`f(Result_Err(err))` for
`func f[T any](r Result[T])`). Go has no inference from later uses. Tests:
`test/enuminfer.go`, `test/enuminfer_err.go`,
`go/types` `TestEnumConstructorTargetInference`.

## Enum switch

An expression switch whose tag has an enum type is an enum switch. Its cases
are variant patterns, not expressions.

```go
switch s {
case Circle(r):    // binds the payload
	return 3.14 * r * r
case Rect(w, _):   // _ ignores a payload value
	return w
case Point, Line:  // several variants; no bindings
	return 0
}
```

Rules:
- The switch must list every variant or have a `default` clause.
- A switch that lists every variant is a terminating statement.
- A pattern names a variant of the tag's type. No package qualifier is used.
- A pattern must give one name or `_` per payload value.
- A clause with several patterns cannot bind payloads.
- `fallthrough` is an error. An init statement is allowed.
- The tag expression is evaluated once.

Implementation:
- The compiler's checker (`types2/enumswitch.go`) rewrites the statement into
  a switch on the `_tag` field, with one payload read per binding. A switch
  that lists every variant gets a `default` clause that panics, so a corrupt
  tag is caught. The rewritten statement is checked and compiled as usual.
  The generated field reads resolve in the enum's package, so an imported enum
  works. The generated `panic` always means the predeclared function.
  If the switch has an init statement, the statement keeps it and becomes a
  tagless switch whose default clause holds the switch on the tag.
- `go/types` must not change the caller's syntax tree. It checks the clauses
  directly (`go/types/enumswitch.go`) and reports the same errors.
- Tests: `internal/types/testdata/check/enumswitch.go` (both checkers) and
  `test/enumswitch.go` (run).

## Predeclared `Option[T]`

`Option`, `Some`, and `None` are predeclared in the universe scope, like `any`.
They need go1.28 (`predeclared Option requires go1.28 or later`). A package or
local declaration with the same name shadows them.

- `Option[T]` is a generic enum lowered like a user enum: `_tag uint8` and
  `_Some_0 T`, with the tag `go:enum:"None:0;Some:1"`. `None` is tag 0, so the
  zero value of `Option[T]` is `None`.
- `Some(x)` is a builtin (`types2/builtins.go`, `_Some`). Its type is
  `Option[T]`, where `T` is the type of `x` after untyped defaulting.
  `Some(nil)` and `Some(None)` are errors. The noder writes the call as the
  composite literal `Option[T]{_tag: 1, _Some_0: x}` (`noder/writer.go`,
  `someLit`), which uses only existing forms.
- `None` is nil-like. It is an untyped value that takes the type of an `Option`
  target, and it is written as the zero value of that type (`exprZero`).
  `nil` is not assignable to an `Option`, and `None` is not assignable to a
  pointer, slice, or other nil-able type. `var x = None` has no target and is an
  error. `None` cannot be compared with `==`, as `nil` cannot be compared with
  a struct.
- Enum switches on `Option` work for the same reasons as for user enums. The
  universe type has a nil package, so `types2` and `go/types` resolve the
  generated `_tag` and payload selectors with that nil package.
- Export data has no format change. The writer does not stub the universe
  `Option`: `doObj` writes its full declaration in each package that refers to
  it, under the existing `builtin` path, and the reader declares it on first
  use (`typeExt` writes no pragma for it). Two other compiler changes make
  instances work:
  - `reflectdata/reflect.go` (`writtenByWriteBasicTypes`): a universe struct is
    not a basic type, so each package emits its type descriptor.
  - `noder/reader.go` (`exprZero`): the zero value of a struct is typechecked.
    `ir.NewZero` returns an untyped composite literal for structs.
- `go/types` mirrors all of it. `universe.go`, `builtins.go`, `operand.go` are
  generated from `types2`. `enum.go` (`isOption`, `isNone`), `expr.go`,
  `typexpr.go`, and `enumswitch.go` are hand-written mirrors.
- Tests: the shared checker tests `src/internal/types/testdata/check/option.go`,
  `option_shadow.go` (package-level shadowing), and `option1.27.go` (the go1.28
  gate, `-lang=go1.27`); `TestBuiltinSignatures` entries for `Some`; run test
  `test/option.go` with `test/option.dir/` (local and package-level shadowing,
  cross-package use, runtime type identity of instances).
- `src/builtin/builtin.go` documents `Option`, `Some`, and `None` (`go doc
  builtin.Option`).

Not done:
- No bare-pointer layout for `Option[*T]`. It is a tag plus a pointer. This
  optimisation is written off.
- The export writer in the vendored `x/tools` (`internal/gcimporter`) knows
  `Option` as a predeclared type (`predeclared.go`). It takes the unused slot
  of gc's internal `any`, because the table is full. `go vet`, `go test`, and
  `go list -export` work. A tool built with an unpatched `x/tools` (gopls,
  staticcheck) fails on export data that mentions `Option`.
- The universe names are not in `api/next/`.

## Printing

`fmt` prints an enum value as its active variant for `%v` and `%+v`:
`Point`, `Circle(2)`, `Rect(2, 3)`, `Some(5)`, `None`. Payloads are printed
recursively with the same verb, so nested enums, `Stringer`s and pointers behave
as usual. `fmt` recognises an enum struct by field 0 (`_tag`, `uint8`) and the
`go:enum:"..."` struct tag, read by `internal/enumtag` (shared with
`encoding/json`); there is no compiler change and no synthesized method. A type with its own `String`,
`Format` or `Error` method wins. `%#v` and the other verbs keep the struct form.
A tag value out of range, or a malformed tag, also prints as a plain struct.
Test: `test/enumfmt.go`.

## JSON

`encoding/json` (both the default `json/v2` engine and the `nojsonv2` legacy
engine) and `encoding/json/v2` use the externally tagged format:

| Value | JSON |
| --- | --- |
| `Shape_Point()` | `"Point"` |
| `Shape_Circle(2)` | `{"Circle":2}` |
| `Shape_Rect(3, 4)` | `{"Rect":[3,4]}` |
| `None` | `null` |
| `Some(5)` | `5` |

- `Option[T]` encodes as its payload, so it replaces a `*T` field without a
  change on the wire. `omitempty` drops `None`, as it drops a nil pointer.
- A `Some` whose payload encodes as `null` (`Some(nilPtr)`, `Some(None)`, a nil
  slice in v1, or a pointer whose pointee is nil at any depth, such as
  `Some(**int)` with a nil inner `*int`) is a marshal error ("Some value
  encodes as null"): it would
  decode as `None`. A non-null nested `Option` (`Some(Some(5))`) is fine. The
  check looks at the value before it is written, so a payload whose own
  marshal method writes `null` is not caught.
- `Option[T]` matches a `*T` field on the wire only. Decoding into an existing
  `Some(struct)` replaces the struct; a `*T` would merge into it.
- Unmarshal accepts exactly these shapes. An unknown variant name, a wrong
  number of payloads, a unit variant given an object, a payload variant given a
  string, or an object with more than one key is an error, and the target is
  left unchanged. `null` leaves an enum unchanged in v1 and resets it to its
  zero value in v2; `null` always sets an `Option` to `None`.
- A type's own `MarshalJSON`/`UnmarshalJSON` (or v2 `MarshalJSONTo`/
  `UnmarshalJSONFrom`) wins. That is the way to get any other format.
- Two struct field tag options change the format of one field of an enum type
  or a pointer to one. On a type that is not an enum, `encoding/json` ignores
  them, as it ignores any unknown option, and `encoding/json/v2` rejects them.
  A wrong use on an enum type is an error in both. The `format:` tag
  option is not used: this toolchain rejects it unless an experimental option
  is set.
  - `adjacent` (any enum, `Option` too): `{"tag":"Point"}`,
    `{"tag":"Circle","value":2}`, `{"tag":"Rect","value":[3,4]}`, `{"tag":"None"}`,
    `{"tag":"Some","value":null}`. Members may come in any order, each only
    once, but a `"value"` before its `"tag"` is buffered, so such values may
    nest at most 32 deep. The payloads keep the default format.
  - `nullable` (`Option` only): a `Some` whose payload encodes as `null` writes
    `null` instead of failing. It decodes as `None`.
  - With `omitempty`, an `adjacent` `None` is dropped by `encoding/json` (its
    legacy empty check) and written as `{"tag":"None"}` by `encoding/json/v2`,
    the same split as for other types.
- Code: `encoding/json/enum.go` (v1 engine), `encoding/json/v2/arshal_enum.go`
  (v2). Tests: `encoding/json/enum_test.go` (runs on both engines),
  `encoding/json/v2/arshal_enum_test.go`, `internal/enumtag/enumtag_test.go`.
- Decision record: `.decisions/log.md` (2026-11-30).

## XML

`encoding/xml` writes an enum as an element that holds one child element,
named after the variant:

| Value | XML |
| --- | --- |
| `Shape_Point()` | `<Shape><Point></Point></Shape>` |
| `Shape_Circle(2)` | `<Shape><Circle>2</Circle></Shape>` |
| `Shape_Rect(3, 4)` | `<Shape><Rect><_0>3</_0><_1>4</_1></Rect></Shape>` |
| `None` | nothing, like a nil pointer |
| `Some(5)` | `5` in the field's element, like a `*int` |

- One payload is the content of the variant element when it always writes
  exactly one element: a basic type, `[]byte`, a struct, or an enum other than
  `Option`. Other payloads (several, or a pointer, interface, slice, array,
  map or `Option`) are child elements `_0`, `_1`, ... A slice payload repeats
  its `_i` element, so an empty slice still keeps the variant.
- A missing payload element decodes as the zero value.
- A `Some` whose payload writes nothing (a nil pointer or interface, or `None`)
  is a marshal error.
- An unknown variant, no variant element, two variant elements, text, or an
  unknown payload element is an unmarshal error, and the target is left
  unchanged. `MarshalXML`/`UnmarshalXML` methods win. An enum cannot be an
  attribute or character data.
- Code: `encoding/xml/enum.go`. Tests: `encoding/xml/enum_test.go`.

## Gob

`encoding/gob` sends an enum as an ordinary struct type, so the gob wire
format does not change. The struct has a string field `Variant`, the variant
name, and one field `P_<variant>_<i>` for each payload of each variant.
`Shape_Rect(3, 4)` is sent as `{Variant: "Rect", P_Rect_0: 3, P_Rect_1: 4}`.

- Only the active variant's payloads are set, and gob does not send zero
  fields. A plain struct with the same field names decodes from it.
- `Option` is an enum like any other here, not a pointer: `Some(nil)` keeps
  its variant.
- A missing or unknown variant name, or a payload of an inactive variant, is a
  decode error, and the target is left unchanged. `GobEncode`/`GobDecode`
  (or binary marshal) methods win.
- Code: `encoding/gob/enum.go`. Tests: `encoding/gob/enum_test.go`.

## Limits (Phase 1)

- The struct tag key `go:enum` is reserved; a struct type that uses it is an
  error. A struct built through the `NewStruct` API with that tag is taken for
  an enum.

- An enum type must be declared at package level. Its constructors and tag
  constants are package-level declarations.
- If the noder checks a package a second time (`GOEXPERIMENT=simd`), the
  generated `panic` of an enum switch follows normal scoping, so a shadowed
  `panic` is used.
- Source cannot write the fields of an enum type, not even in the declaring
  package: `e._tag = 7`, `e._B_0 += 1`, `e._B_0.n++`, `&e._tag`, or a call of a
  pointer method on a payload field is an error ("cannot assign to field _tag of
  enum type E"). A slice of an array payload (`e._B_0[:]`) aliases it and is an
  error too ("cannot slice field ..."). A composite literal that sets a field
  (`E{_tag: 7}`) is an error ("cannot build enum type E with a composite
  literal") except in the generated constructors, which are recognized as the
  package-level function `E_Variant` that the compiler declares. The empty
  literal `E{}` is the zero value and stays allowed. Reads are allowed.
  Conversion ignores struct tags, so a conversion between an enum type and a
  non-enum struct with the same fields, or between pointers to them, is an
  error too ("cannot convert between an enum type and a non-enum type").
  Conversion between two enum types with the same variants stays allowed.
- Flat field layout, not a union: every variant's payload occupies its own fields.
- Constructor/tag synthesis exists in two places (compiler `noder` and the
  `go/types` tooling bridge); keep the naming scheme in sync if it changes.
