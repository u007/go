# Go with tagged enums and no nil surprises

This toolchain (`devel go1.28-tagged_enums`) adds three things to Go:

1. **Tagged enums** with payloads and an exhaustive `switch`.
2. **`Option[T]`**, predeclared, with `Some` and `None`.
3. **Strict mode**: the compiler rejects nil misuse of pointers, funcs, and
   interfaces. It is on by default for a main module at `go 1.28`.

Old code still compiles. `enum` is a soft keyword. GOROOT, dependencies, and
modules before `go 1.28` are not strict. No runtime or backend change: an enum
lowers to a struct.

All examples below compile and run with this toolchain.

## 1. Tagged enums: one declaration, not five

### Before

```go
type Shape interface{ isShape() }

type Circle struct{ R float64 }
type Rect struct{ W, H float64 }
type Point struct{}

func (Circle) isShape() {}
func (Rect) isShape()   {}
func (Point) isShape()  {}

func Area(s Shape) float64 {
	switch s := s.(type) {
	case Circle:
		return 3.14159 * s.R * s.R
	case Rect:
		return s.W * s.H
	case Point:
		return 0
	default:
		panic("unreachable") // until someone adds a Triangle
	}
}
```

### After

```go
type Shape enum {
	Circle(float64)
	Rect(float64, float64)
	Point
}

func Area(s Shape) float64 {
	switch s {
	case Circle(r):
		return 3.14159 * r * r
	case Rect(w, h):
		return w * h
	case Point:
		return 0
	}
}
```

What you no longer write:

- The marker interface and one marker method per variant.
- One struct type per variant.
- The `default: panic(...)` clause. The compiler adds it.
- Constructors. The compiler generates `Shape_Circle(r)`, `Shape_Rect(w, h)`,
  `Shape_Point()`, also for generic enums and across packages.

What you get that plain Go cannot give:

- **Exhaustiveness.** Add a variant, and every switch that misses it fails to
  compile: `enum switch on Shape is missing cases Triangle (or a default)`.
  With an interface, the same change compiles and panics in production.
- **A closed set.** No other package can add a variant.
- **No nil variant.** A `Shape` interface value can be nil. An enum value
  cannot.
- **A complete switch is a terminating statement.** No dummy `return` after it.
- **Value semantics.** No allocation to box a variant. `==` works.

Generic enums work too:

```go
type Result[T any] enum {
	Ok(T)
	Err(error)
}

switch parse(s) {
case Ok(n):
	fmt.Println("ok", n)
case Err(e):
	fmt.Println("err", e)
}
```

## 2. `Option[T]`: "may be absent" is in the type

```go
type User struct {
	Name  string
	Email Option[string]
	Boss  Option[*User]
}

func bossName(u *User) string {
	switch u.Boss {
	case Some(b):
		return b.Name // b is a non-nil *User
	case None:
		return "(none)"
	}
}
```

- The zero value of `Option[T]` is `None`. A struct field, a map miss, and a
  fresh slice slot are all a valid `None`.
- `map[string]Option[*User]` replaces the `v, ok := m[k]` plus `v != nil` pair:
  `return users[name]` is the whole lookup.
- `Option[string]` replaces `*string` for optional fields. No pointer, no
  allocation, no accidental sharing.
- You cannot read the payload without a `switch`. The absent case is never
  forgotten.

## 3. Strict mode: the compiler does the nil checks

In a strict file, `*T` means "never nil". The compiler proves it.

```go
func get() *T { return nil }        // error: cannot use nil as *T value
var p *T                            // error if read before assignment
f, err := os.Open(name)
f.Name()                            // error: f may be nil here; check f != nil first
_ = &Conf{}                         // error: struct literal must set field Log
s := make([]*T, 3)                  // error: *T is zero-unsafe; use a literal or append
```

- A nil check narrows: after `if f == nil { return }`, `f` is non-nil.
- A call that never returns narrows: `if p == nil { t.Fatal() }`.
- The compiler computes facts for every function, also in std and
  dependencies, and stores them in export data. `errors.New(x).Error()` needs
  no check, because `errors.New` never returns nil.
- A function that takes `*T` in strict code never checks it for nil. The
  callers already proved it.

## Is the code more DRY? Honest answer

**Yes, for data modelling.**

- A sum type is one declaration. The interface, variant structs, marker
  methods, constructors, and unreachable defaults go away.
- The list of variants exists in one place. The compiler checks every switch
  against it. Before, each `switch` repeated the list unchecked.
- "Absent" has one spelling, `Option[T]`. It replaces `*T`-as-optional,
  `(v, ok)`, sentinel values, and `sql.NullString`-style wrapper types.
- Inside strict code, the defensive `if p == nil` at the top of each function
  goes away. One proof at the boundary covers every callee.

**No, at the boundary with existing libraries.**

- The `(T, error)` idiom needs a second check. After `if err != nil { return }`
  the result is still nullable unless the facts prove otherwise:
  `req, err := http.NewRequest(...)` then `req.URL` is an error until
  `req != nil` is checked.
- `map[K]*T` reads, `make([]*T, n)`, `new(S)` with pointer fields, named
  results, and `recover` are errors in strict code. Each has a replacement, but
  ported code must change.
- Fields and globals of library types, such as `os.Stdout` and `req.URL`, need
  a local variable plus a nil check, or they give a warning.

Net: strict mode moves nil checks from "everywhere, by convention" to "once,
at the edge, by compiler order". New code written with enums and `Option`
gets shorter. Code that mostly glues std APIs gets a few more checks, and each
one guards a real nil.

## Limits today

- **Flat layout.** An enum stores every variant's payload side by side. An enum
  of `int`, `string`, and `[64]byte` is 96 bytes. A real union needs backend
  work.
- **Fixed wire formats.** `fmt` prints `Circle(2)`. `encoding/json` writes
  `{"Circle":2}`, or `{"tag":"Circle","value":2}` for a field tagged
  `adjacent`; `Option` writes `null` or the value. `encoding/xml` and
  `encoding/gob` match the variant by name. For any other format, write the
  marshal methods by hand.
- **Constructor names.** Construction is `Shape_Circle(1)`, the pattern is
  `Circle(r)`. A generic constructor takes its type arguments from the type it
  is assigned to (`var r Result[int] = Result_Err(err)`, `return
  Result_Err(err)`). With no such type (`r := Result_Err(err)`, a comparison)
  write `Result_Err[int](err)`.
- **Inside the declaring package** code can read the lowered fields
  (`e._tag`). It cannot write them, take their address, slice an array payload,
  build a value with a keyed literal (`Shape{_tag: 9}`), or convert a plain
  struct with the same fields to the enum. Other packages cannot see them.
  Only `unsafe` can still break an enum.
- **Zero value.** `var s Shape` is the first variant with zero payloads. Put
  the neutral variant first.
- **Enums are package-level only.**
- **Tools.** gopls, staticcheck, and any tool built with upstream `x/tools`
  cannot read this toolchain's export data until the patches in
  `docs/patches/` land upstream.
- **Soundness boundary.** Non-strict code can still pass nil into strict code.
  Strict mode proves strict code. It does not check its callers.

Details: `docs/tagged-enums.md`, `TODO.md`, and
`docs/superpowers/specs/2026-11-18-strict-non-nullability-design/`.
