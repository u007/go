# TODO — Tagged Enums (Phase 1)

Status: Phase 1 is implemented end to end and verified — parser, both type
checkers, compiler lowering, auto-generated constructors and tag constants, the
tooling bridge, and tests. Remaining items are upstream/maintenance concerns.

## Constructors and tag constants (Step 3) — DONE

`cmd/compile/internal/noder/enumsyn.go` synthesizes, before type checking:

```go
func Shape_Circle(p0 float64) Shape { return Shape{_tag: 0, _Circle_0: p0} }
const _Shape_Circle uint8 = 0
```

plus generic forms (`func Option_Some[T any](p0 T) Option[T]`). Verified
same-package and cross-package (run + vet).

### Tooling bridge
`go/types` cannot run the noder, so `go/types/enum.go`'s
`enumConstructorDecls` builds signature-only `*ast.FuncDecl` / tag `const`
nodes. `collectObjects` declares them with the declaring file's own
declarations, so `go vet`/gopls resolve them. The caller's AST is not changed
(`TestEnumConstructorBridgeLeavesAST`, `src/go/types/enum_test.go`). The
synthesized identifiers are in `Info.Defs` but not in the AST.

## Open design decisions: enums

- Done: JSON in the externally tagged format, both engines and `json/v2`, with
  the `adjacent` and `nullable` field tag options; `encoding/xml` and
  `encoding/gob` (`docs/tagged-enums.md` "JSON", "XML", "Gob").
- Done: a generic constructor infers its type arguments from the target type
  (`enumCtorTargs`), the lhs of any assignment, the other operand of a
  comparison, and, for a generic callee, from the other arguments
  (`enumCtorCall`). Deliberate limit: no target (`r := Result_Err(err)`,
  `any`, `_ =`) and a generic callee whose type parameters only the
  constructor call supplies still need `[T]`; Go does not infer from later
  uses. A deferred constructor call (one that cannot infer from its own
  arguments) gives no type to the callee's inference either.
- Not done: a union (non-flat) layout. Enums lower to a flat struct with one
  field per payload value of every variant, so size grows with the sum of all
  variants. Overlapping payloads needs GC pointer-map and reflect decisions.

## Tests

- Shared checker testdata: `src/internal/types/testdata/check/enums.go`
  (basic/generic/pointer+type-param variants, duplicate and empty-enum errors,
  `enum`-as-identifier compatibility).
- Branch coverage: `TestEnumTooManyVariants` in
  `src/cmd/compile/internal/types2/enum_test.go` and `src/go/types/enum_test.go`
  (the >255-variants path, impractical as testdata).
- Parser: `src/cmd/compile/internal/syntax/testdata/enums.go`,
  `.../enum_compat.go`. gofmt golden: `src/cmd/gofmt/testdata/enum.*`.

## Upstream dependency patch (NOT submitted)

- `src/vendor/golang.org/x/tools/go/ast/{edge/edge.go,inspector/walk.go}` carries
  the inspector support for `ast.EnumType` / `ast.EnumVariant`.
- The upstream-submittable change is `docs/patches/x-tools-enum-inspector.patch`.
- `internal/gcimporter/predeclared.go` (in `src/vendor` and `src/cmd/vendor`)
  lists the predeclared `Option` in the unused slot of gc's internal `any`.
- `internal/gcimporter` (`iexport.go`, `iimport.go`, `ureader.go`) and
  `internal/pkgbits` carry the strict bit of a type; the indexed format
  (`iexport.go`, `iimport.go`) also carries the facts, and `bimport.go` keeps
  the column of a fact position; `unitchecker` reads `Strict` and `GoRoot`
  from the vet config. Patch for all of these and for `Option`:
  `docs/patches/x-tools-strict.patch`.
- `src/cmd/vendor/golang.org/x/mod/modfile/rule.go` parses the `strict`
  statement of `go.mod`. Patch: `docs/patches/x-mod-strict.patch`.
- `moddeps` reports all of these files.
- Open: the pristine `x/tools` (v0.52.1-0.20261030190145-0f433775b36d) and
  `x/mod` v0.42.0 sources are not in the local module cache, so the patches
  were checked against the merge-base blobs of this repository (`37939dec89`)
  instead. Re-check them against the real module sources once available.
- **Nothing has been pushed to `golang.org/x/tools`** — this is an offline
  worktree. Land the patch upstream, bump the dependency, and re-vendor.
- Confirmed: non-short `cmd/internal/moddeps` (`TestAllDependencies`) **fails**,
  and the diff it reports is exactly the vendored files listed above, in both
  `src/vendor` and `src/cmd/vendor`. `go mod vendor` would revert them. All are
  expected until upstreamed.

## Build environment

- `src/go.mod` / `src/cmd/go.mod` are at `go 1.28` (diff empty), built with the
  go1.28 bootstrap.
- `src/cmd/dist/build.go` and `src/cmd/go/internal/cfg/cfg.go` worktree hacks
  were **reverted** (diff empty). The tree rebuilds and passes all checks
  without them; `GOTOOLCHAIN=local` must be passed on the command line instead.
- `VERSION` (tracked) is required by `make.bash` (`devel go1.28-tagged_enums`).
  `Makefile` (tracked) is an optional build/install wrapper. Neither is part
  of the requested feature; do not stage changes to them with the feature
  change.

## Build / verification

- Build: `cd src && env -u GOROOT -u GOFLAGS GOROOT_BOOTSTRAP=/Users/james/sdk/go1.28-tagged_enums GOTOOLCHAIN=local ./make.bash`
- **Always run the built toolchain with `GOTOOLCHAIN=local`.** The host shell
  exports `GOTOOLCHAIN=go1.27.4`, which silently re-execs the stock SDK.

## Strict non-nullability (`//go:strict`) — Phase 1

Spec: `docs/superpowers/specs/2026-11-18-strict-non-nullability-design/INDEX.md`.
Implemented in `cmd/compile/internal/syntax` (directive) and
`cmd/compile/internal/types2` (`strict*.go` plus hooks). Tests:
`types2/testdata/strict/`, `TestStrict`, `TestStrictHelpers`,
`test/strictslice.go` (run-time reslice bound).

`go/types` generates `strict.go`, `strict_facts.go`, `strict_flow.go`,
`strict_zero.go`, `strict_assign.go` and `enumwrite.go` from the `types2` files (`filemap` in
`src/go/types/generate_test.go`; run `go test -run=Generate -write=all` in
`src/go/types` after editing a `types2` file, never edit the `go/types` copy).
The parts that depend on the syntax-tree shape live in a hand-written
`strict_ast.go` in each package, with the same declarations: keep the two in
step (`binaryCond`, `starOperand`, `instOperand`, `isAddrOf`, `posArg`,
`inStrictFile`, `strictNamedResults`, `flowCaseCond`, `assignedNames`,
`exclusionScan.visit`/`funcLit`, `paramScan.stmt`/`visit`). The `types2` copy
alone holds `strictSliceExpr` and `isEnumGenPanic`'s real body.

### Project-level strict mode

- Strict is the default: every Go file of a main module at go 1.28 or later
  is strict. `strict off` in `go.mod` turns it off for the module, and a
  `//go:nostrict` line before `package` exempts one file. `cmd/go` passes
  `-strict` to the compiler and `Strict` in the vet config, for packages of
  main modules only. GOROOT, dependencies, and modules before go 1.28 stay
  non-strict. Generated files (`_testmain.go`, `_cgo_gotypes.go`) carry
  `//go:nostrict`. Test: `cmd/go/testdata/script/mod_strict.txt`.
- Older Go toolchains reject a `go.mod` that contains `strict off`.
- gopls and other tools that load packages without `cmd/go` do not know the
  module default. They treat a file without `//go:strict` as non-strict.
- Pre-existing, unrelated: `cmd/go` script test `version_goexperiment` fails
  because `VERSION` holds `devel go1.28-tagged_enums`, which
  `go/version.IsValid` rejects.
- Strictness crosses packages. Export data marks a pointer, function, or
  interface type that a strict file writes (`pkgbits.TypeStrict`; `strictType`
  in vet fact files). Only packages with strict types use the new code, so
  export data of other packages is unchanged. Test: `test/strictpkg.go`.
- An imported named type is strict if its underlying type literal is. This
  differs from the local rule (declaring file) for `type P Q` where `Q` comes
  from a file of the other strictness.
- Open: a `strict` line in the `go.mod` of a dependency is ignored. A tool
  built with an unpatched `x/tools` cannot read export data of a strict
  package.

- Generic functions: a call in a strict file of a generic function that is
  not strict treats a strict type argument as nullable in the results
  (`strictInstanceResults`): such a function may return the zero value of a
  type parameter, as `cmp.Or[*T]()` does. A named strict type argument there
  is an error. Each function's declared strictness is exported as a trailing
  bool of its object record (readers that do not know it stop before it), and
  as tag `'S'` for strict generic functions in vet fact files.
- Soundness tests: `types2/testdata/strict/soundness/` (a non-strict library
  file whose functions return nil on rare paths: named and deferred results,
  recover, recursion, package variables, function values, closures,
  interfaces, method values, generics, error results, fields, collections,
  aliasing, reassignment). Every unchecked use must stay an error.

- Library nil warnings (Phase 1 of the library-warning plan): in a strict
  file, a use that needs a value (selector, dereference, index of a pointer to
  an array, call of a function variable) of a nullable value that is not a
  local variable — a field, a package variable, a map or slice element, or a
  call result — reports `strict: warning: X may be nil; assign it to a
  variable and check it != nil`. Code `NilWarning`: the checker passes it to
  the Error handler but never returns it from Check and never stops on it.
  The compiler prints it with `base.WarnfAt`; `cmd/go` replays it from the
  build cache; vet prints it to stderr and exits 0. Tests: `use.go`
  (`useUntracked`). A tool that treats every reported error as fatal (gopls
  shows them as errors) sees warnings as errors.
- Function facts (Phase 2): both checkers compute, for every function and
  method declared with a body in every file (std and dependencies too), two
  facts once all bodies are checked (`strict_facts.go`): *never returns* (no
  return statement or deferred call that may recover, and the body ends in a terminating statement,
  where a call that never returns terminates; least fixed point; seeds
  `runtime.Goexit`, `syscall.Exit`) and *result i never nil* (every return
  proves it: an address, a function literal, a concrete value boxed in an
  interface, a strict or narrowed value, or a call of a function whose result
  is never nil; greatest fixed point; none with a deferred call that may
  recover, with a defer statement and named results, or with a bare
  return). Strict code uses the facts of called functions: a call statement
  that never returns ends the flow (`if p == nil { t.Fatal() }` narrows), and
  a call whose result is never nil needs no check (`errors.New(x).Error()`).
  Facts travel as a trailing `uint64` of each function record and after the
  methods of each type record in the unified export data, and after each
  signature in the indexed export format (vet's fact files and `go list
  -export`). The build cache keys on export
  data, so a fact change rebuilds dependents. Tests: `TestFuncFacts` (both
  checkers), `test/strictfacts.go`.
  - Same-package facts: each body's facts are set once it is checked, with
    the facts known so far (`bodyChecked`), and a body in a strict file first
    checks the bodies it may call, found by name (`checkBody`), so a helper
    declared below its caller narrows and a constructor needs no check.
    `computeFacts` completes the facts for the export data. Non-strict files
    keep the usual body order. Tests: `testdata/strict/samepkg`.
  - Chains and cycles: the bodies that a strict body may call are checked
    first, and so on for those bodies, whatever their files (`checkBody`,
    deep). When the body that a cycle of calls came back to is checked, the
    facts of the cycle are completed (`fixFacts`), so later callers see them.
  - Ordering: a strict body, and a strict function literal outside a
    function (`var f = func() {...}`), first checks the bodies it may call
    (`checkCallees`), including those of bodies that were checked without
    that step (a non-strict body checked before the helper it calls), and
    then completes the facts of all bodies checked so far (`completeFacts`),
    so it never sees facts that were only pending on a body checked later.
    A selector `x.m` orders every method named `m`, also inside cycles.
    Every call that `callee` resolves to a function of the package (plain,
    method, method expression, promoted method, explicit instantiation) finds
    its body checked. Tests: `testdata/strict/samepkg` (`forms`, `litUse`,
    `earlyUse`, `Cy`).
  - Limit: inside a cycle of calls through a strict body, the strict body is
    checked before the facts of the cycle that depend on its own facts are
    known. `S` (strict) calls `A`, and `A` returns the result of `S`: `S` sees
    no never-nil fact for `A`, and may warn, although the final facts of `A`
    hold. Its facts follow from its flow, which needs the facts of `A`, and a
    body is not checked twice. A missing fact only costs precision; pinned by
    `Back`/`Start` in `testdata/strict/samepkg`. Facts that do not depend on
    the strict body are known.
  - Limit: a call through a variable, a field, a parameter, or a local bound
    to a function or method value has no callee, so it has no facts (the value
    may change); this is not a gap.
  - A result of a call with several results is proven too: after
    `p, err := f()`, `p` needs no check if result 0 of `f` is never nil.
  - Defer (fact *never calls recover*, bit 63, so parameter facts cover
    parameters 0–30): a defer statement keeps the facts unless a deferred
    call may call recover directly: a function literal that mentions
    `recover`, `recover` itself, a function or method without the fact, or a
    function value. `defer mu.Unlock()` and `defer f.Close()` keep them.
    With any defer statement, named results get no never-nil fact, since a
    deferred call may change them. A defer statement that mentions a
    parameter decides it without a use, and does not end the scan.
  - A call of `new` is proven non-nil, like an address.
  - Deferred function values (fact *result i is a function that never calls
    recover*, bits 16–30): `defer cancel()` keeps the facts if `cancel` is a
    local variable with exactly one bound value, its address is not taken,
    and the value is a function literal without `recover`, a declared
    function or method with the never-calls-recover fact, or a result of a
    call with the new fact (`context.WithCancel`, `WithTimeout`).
    (`quietFn`, `factsBind`, `fnVar`.) A returned local variable
    (`return cancel`) gives the function-result fact under the same rule
    (`quietVar`). A parameter, a named result and a type switch variable are
    never such a variable: their values are not all bindings in the body.
  - A deferred interface method (`defer resp.Body.Close()`) is assumed not to
    call recover directly (`ifaceMethod`): its implementations are not known.
    Strict code cannot break the assumption (`strict: recover is not
    allowed`); a non-strict method whose body calls `recover` itself can, and
    then a fact may hide a nil warning. Decided by the user on 2026-11-26.
    Narrowed after review on 2026-11-27: the never-returns fact does not use
    the assumption (`deferIface`), since it would leave strict code after
    the call unchecked, and a method value (`f := x.Close; defer f()`) is no
    longer assumed quiet.
  - Review fixes of 2026-11-27 (tests: `narrow5.go`, `samepkg`,
    `TestFuncFacts`): a break in a clause entered by fallthrough keeps the
    fallen-through state; the right operand of `&&` and `||` is checked with
    the left operand's narrowing (`flowRight`); a pointer boxed in an
    interface parameter, a value parameter with a pointer-receiver method
    call, and an unevaluated operand (constant `len`/`cap`, `unsafe`
    functions, range over an array without an element variable) give no
    dereference fact.
  - By design: a deferred parameter, field, or package variable of function
    type counts as may recover, so it drops the facts. Its value is not known
    in the body (the caller, or any code that assigns the field or variable,
    may pass a function that calls `recover`), so no body-local proof exists.
  - A deferred function of the same package whose body is checked later:
    `computeFacts` runs the parameter scan again once its fact is known
    (`scanParams`).
  - Generic methods (methods with their own type parameters): the importers
    read the rest of their records, so their facts and their strict mark
    reach strict callers. Tests: `test/strictfacts.go` (`genericMethods`).
- Parameter facts (Phase 3): a third fact, *parameter i is dereferenced*: a
  call panics if it is nil. The checker records the uses of a parameter that
  panic on nil while checking a body (`factsDeref`, `factsArgs`), then reads
  the top-level statements in order: the first statement that mentions the
  parameter must surely evaluate such a use, or pass the parameter to a
  dereferenced parameter (least fixed point). In a statement other than a
  simple one only the header is surely evaluated, and the scan ends after a
  statement that has a return or goto statement. In a strict file, an argument
  that may be nil for a dereferenced parameter is a
  warning naming the function, the parameter, and the position of the use
  that panics (for a parameter passed on, the use in the callee). Facts
  share the `uint64` (layout as of 2026-11-29, from the constants in
  `strict_facts.go`; the older descriptions here are stale): bit 0 never
  returns; bits 1–10 result i never nil; bits 11–20 result i a function that
  never recovers; bits 21–40 parameter i dereferenced; bit 41 receiver
  dereferenced; bit 42 never calls recover; bits 43–62 parameter i may be
  zeroed; bit 63 receiver may be zeroed. The positions follow
  the facts in export data (`FuncDerefs`). Tests: `TestFuncFacts`,
  `test/strictfacts.go` (`params`).
  - The fact means that a call does not return normally if the argument is
    nil: after `if debug { log() }` or a loop without a return, a
    dereference still counts, though the call may stop earlier (panic, exit)
    than at the reported position.
  - Receiver facts: a method that dereferences its pointer receiver has the
    fact for the receiver, so `p.M()` dereferences the parameter `p` if `M`
    does. A method value that loads `*p` (a value receiver, or a method
    promoted through an embedded field) dereferences `p` itself. `&T{p.f}`
    and `&p.f` are uses; only `&p` takes the address of `p`.
  - By design: must-dereference only. A dereference after an early return or
    inside a branch (`if c { return }; p.N`) gives no fact, so no warning. The
    fact says that a call does not return normally if the argument is nil;
    after an early return the call returns normally with a nil argument, so a
    fact there would be false. A weaker may-dereference fact would be a new
    fact with its own meaning, and a warning on every call that might panic.
  - Vet positions (closed): vet and `go build` print the same dereference
    position (`$GOROOT/src/fmt/print.go:298:11`). The fake file set of the
    x/tools importer (`bimport.go`) now gives every line 256 bytes, so a
    column survives (a column of 256 or more is recorded as 256), and a vet
    run that only computes fact files of a standard package parses its files
    as `$GOROOT/...` (`unitchecker.Config.GoRoot`, set by `cmd/go`).
    Test: `strict_facts_chain.txt` (`deref`; the line and column are those of
    `fmt.Fprintln`, update them if `fmt/print.go` changes).
    Remaining (not tested): a package outside GOROOT built with `-trimpath` prints the
    trimmed path from the compiler and the absolute path from vet.
  - A nil receiver needs no fact-based warning (closed 2026-11-27): a method
    call `x.M()` uses `x`, which is an error for a tracked variable and a
    warning for a field or call result (`strictUse`), and the receiver of a
    method expression `(*T).M(p)` is an argument of a non-nil parameter type,
    so a value that may be nil is an assignability error. Pinned by
    `testdata/strict/samepkg` (`receivers`). Slice and map parameters get no
    fact (nil is valid for reads).
  - Test: `TestFuncFacts` imports `unsafe` through a test importer, and
    `unsafe.Sizeof(*p)`, `Offsetof(p.f)` and `Alignof(*p)` give no fact.

### Known soundness gaps (not fixed)

- **Non-strict code writes nil into strict data it receives.** Partly
  closed (2026-11-27) by the fact "parameter i may be zeroed": a body that
  calls `clear` on a slice parameter, or a slice of it, or passes one to such
  a parameter, has it, and export data carries it. A strict caller gets a
  warning when the elements must not be nil, unless the argument is a call or
  composite literal, or gets the result (`s = slices.Delete(s, 0, 1)`,
  `x.s = f(x.s)`). `slices.Delete`, `DeleteFunc`, `Compact`, `CompactFunc`
  and `Replace` have the fact.
  - The fact is also set by `s[i] = nil`, `s[i] = *new(E)` and
    `var zero E; s[i] = zero` (`s` a slice parameter or a slice expression of
    it; `zero` a local declared without a value, never assigned and its
    address never taken: `zeroVars`, `factsStore`). For a struct or array
    `zero` (closed: `ZeroStructVar`, `ZeroArrayVar` and the cases around them
    in `TestFuncFacts`, `zeroSlots` in `testdata/strict/samepkg`) every
    evaluation of its name in the body must be the value of such a store into
    an element of the parameter's slice type (`zeroVar.uses`, `stores`): a
    field or element write, an address, a pointer-receiver method, a slice of
    an array, a closure, a conversion to an interface, or a plain read all
    count as a change. The test is conservative (a read costs the fact).
  - Pointer to a slice (closed 2026-11-29): for a parameter `p *[]E` the
    bit of the parameter means the elements of the slice that `p` points at.
    Set by `clear(*p)`, `clear((*p)[a:b])`, `(*p)[i] = nil`/`*new(E)`/zero var,
    passing `*p` or `p` on to a zeroing parameter, and `*p = X` for an `X`
    that may hold the zero value (`ptrStore`: make, literal, call, a variable
    that is not an unchanged parameter, `append(*p, nil)`). `*p = nil`,
    `*p = (*p)[1:]`, `*p = append(*p, v)` and
    `*p = append((*p)[:i], (*p)[j:]...)` give no fact. A pointer parameter is
    never dropped for being reassigned (the elements are the caller's whatever
    it points at later); a slice parameter `s` passed as `&s` (or as the
    receiver of a pointer method) to a zeroing pointer parameter has the fact
    although `&s` counts as a reassignment (`bodyFacts.forced`). Strict
    caller: `wipe(&x)`, `wipe(p)` warn ("may leave nil elements in the slice
    that &x points to"), except `&T{...}`; no "use only its result" remedy and
    no assign-back exemption. Tests: `TestFuncFacts` (`Ptr*`),
    `testdata/strict/samepkg` (`ptrZero`), `test/strictfacts.dir`
    (`zeroing`). Not covered: a pointer to a struct or array that holds
    slices (`func f(p *Holder) { clear(p.s) }`), `PtrStruct`/`PtrArray` in
    `TestFuncFacts`, stay a documented gap; and `s := *p; clear(s)` (an alias
    of a parameter is not tracked, as `t := s; clear(t)` is not for a slice
    parameter).
  - Slice receiver (closed 2026-11-29): the receiver of a method has the bit
    `factZero << maxFactParams` (bit 63, verified free). Set by the same rules
    as for a parameter, also for a pointer receiver `func (l *L) M() {
    clear(*l) }`, and by a method call that passes the receiver on
    (`l.Wipe()`, `l[1:].Wipe()`, `(&l).WipePtr()`, a method expression
    `L.Wipe(l)`); calling a pointer method on a slice variable takes its
    address, so it counts as `&l`. Strict caller: `x.Wipe()` warns where the
    elements must not be nil, also through a pointer (`p.Wipe()`) and an
    embedded field (`f.Wipe()`, the elements are those of the method's
    receiver type), except a receiver that is a new value (a call or composite
    literal, `&T{...}` for a pointer method). Assigning the result back is no
    exemption (that exemption is the gap-3 shortcut below, not extended). The
    check needs the type of `x`, which `recordSelection` now stores
    (`Checker.funcRecvs`). A type declared in a non-strict file has nilable
    elements, so its methods warn only if the type is declared in a strict
    file (`Ring` in `samepkg/facts.go`, `f2.go`). Tests: `TestFuncFacts`
    (`R*`), `samepkg` (`recvZero`), `test/strictfacts.dir` (`zeroing`).
    Not covered: a method value (`f := x.Wipe; f()`), as for a function
    value; a struct receiver that holds a slice (`w.RField`).
  - STOPPED, needs a decision (`s = f(s)`, gap 3): the assign-back exemption is
    a shortcut for `slices.Delete`, which zeroes only elements its result does
    not keep; `func f(s S) S { clear(s); return s }` zeroes elements the result
    keeps and is accepted too. Telling them apart needs a per-parameter fact
    "zeroing is tail-only" (about 20 bits, so a second fact word `facts2`
    carried next to the first in the API, unified and indexed export data
    (format version 6), vet facts and `docs/patches/x-tools-strict.patch`).
    Not built: the proof shape in the task, `clear(r[len(r):hi])` with `r` the
    variable that every return statement returns, covers only
    `slices.Delete`. The others need a broader rule:
    - `DeleteFunc`, `Compact`, `CompactFunc`: `clear(s[i:]); return s[:i]` (the
      low bound is a variable `i`, the return is a slice expression);
    - `Replace`: `clear(s[len(s2):]); return s2` (the cleared root `s` is not
      the returned `s2`), and `clear(s[tot:]); return r` with `r := s[:tot]`;
      its returns also differ (`Insert(...)`, `s2`, `r`), so there is no single
      returned variable.
    The rule that would cover all five: for each `clear(b[k:...])`, the next
    return in the same block returns `b[:k]`, or a variable bound once to
    `b[:k]` or to `append(b[:i], ...)` with `k == len` of it, and neither `b`
    nor `k` changes in between; plus transitivity through zeroing parameters
    only if the callee's fact is tail-only and the caller returns the call's
    result. Decide that rule (and the two-word fact format) before building
    it; building only the literal shape would make `s = slices.DeleteFunc(s,
    f)` warn. The assign-back exemption is unchanged and no new one was added.
  - A parameter that the body assigns a value not rooted at it (the
    parameter, a slice expression of it, or `append` whose first argument is
    rooted) has no fact, wherever the assignment is, also in a function
    literal (the declared function is `check.declSig`), and also if its
    address is taken (`&s`, a pointer-receiver method call; `factsWrite`,
    `factsAddr`, `factsReassigned`). Closed: `ZeroReassignLit`,
    `ZeroReassignLitDeep`, `ZeroReassignLitLate`, `ZeroReassignAddr`,
    `ZeroReassignAddrLate`, `ZeroReassignRecv` in `TestFuncFacts`.
  - To make room in the 64-bit fact word, facts now describe 10 results and
    20 parameters (were 15 and 31).
  - The standard `go/importer` ("gc") delivers facts (closed). It reads the
    indexed format that `cmd/export` writes for `go list -export`; that format
    now has version 5 and carries the facts and dereference positions as vet's
    fact files do (`cmd/vendor` and `src/vendor` copies of x/tools
    `iexport.go`/`iimport.go` are identical again). Test:
    `go/importer` `TestFuncFacts` (`errors.New`, `slices.Delete`,
    `slices.DeleteFunc`). Cost: a reader of upstream x/tools rejects version 5
    data ("unstable iexport format version"), so tools built from upstream
    x/tools cannot read `go list -export` data of this toolchain.
    (Unchanged by the pointer and receiver facts of 2026-11-29: they use bits
    of the existing word, so the format is still version 5, and no second
    fact word exists.)

- **Non-strict code.** Non-strict files get no strict errors. They can pass
  `nil` to a strict function, write `nil` into a strict slice they receive, or
  instantiate a generic function that makes zero values. This is the design
  boundary (Rule 1); only a runtime check at the boundary can close it.

### Deferred

- API check: **DONE.** `api/next/90001.txt` lists the new exported names
  (`go/ast` `EnumType`/`EnumVariant`/`File.Strict`/`File.NoStrict`; `go/types`
  `EnumInfo`/`EnumVariantInfo`/`Struct.EnumInfo`/`Struct.SetEnumInfo`/
  `IsStrict`/`MarkStrict`/`FuncFacts`/`SetFuncFacts`/`FuncDerefs`), so
  `go test cmd/api -run TestCheck` passes. `90001` is a placeholder approval
  number (no real proposal exists yet); rename the file and its `#NNNNN`
  suffix if an issue/proposal number is assigned.
- Enum switch (`docs/tagged-enums.md`) limits:
  - Enum information crosses packages in the `go:enum` struct tag of `_tag`
    (`enumInfoOfTag`). Both checkers reject that tag key in source. A struct
    built through the `NewStruct` API with that tag is still taken for an enum.
  - `types2` rewrites the statement and `go/types` checks it directly. Keep the
    two `enumswitch.go` files in sync; the shared testdata guards the errors.
  - Source cannot write a field of an enum type (`enumwrite.go`, generated for
    `go/types`; error codes `UnassignableOperand` and `UnaddressableOperand`).
    Covered: assignment, op-assignment, `++`/`--`, multi-assign, range and
    receive targets, `&`, and a pointer-method call on the field, also for
    storage inside a payload (`e._B_0.n = 1`, `e._B_0[i] = 1`), a slice of an
    array payload (`e._B_0[:]`), and a composite literal that sets a field
    outside the generated constructors (`E{_tag: 7}`; `enumLit`), and a
    conversion between an enum and a non-enum struct (`enumMismatch`). Residual: only
    `unsafe` can build an inconsistent value.
- Still hand-written mirrors: `enum.go` and `enumswitch.go` (by design, see
  above) and the two `strict_ast.go` files (about 390 and 440 lines: `visit`,
  `funcLit`, `paramScan.stmt`/`visit` re-implement the same walk over different
  AST shapes). Drift there is guarded only by the shared strict testdata; a
  further split of `exclusionScan.visit` into per-node hooks could shrink them.
- Phase 3, predeclared `Option[T]`: done for construction, enum switch, and
  cross-package use (`docs/tagged-enums.md`, "Predeclared `Option[T]`").
  It is the nullable syntax in strict code: its zero value is `None`, an enum
  switch gives a strict payload, a nullable value cannot enter a strict
  `Option`, and `Some` of a narrowed variable has a strict payload
  (`types2/testdata/strict/option.go`).
  Open:
  - A tool built with an unpatched `x/tools` (gopls, staticcheck) fails on
    export data that mentions `Option`. See the upstream patch section.
  - Written off: a bare-pointer layout for `Option[*T]`. It stays a tag plus a
    pointer.
  - The universe names are not in `api/next/`.
- Phase 3, func and interface types: done (spec parts 01, 02, 03, 05, 07).
  A func or interface type written in a strict file is strict, with the pointer
  rules: nil is not assignable, nullable values need a nil check first,
  zero-value rules apply, and `error` is exempt. Predicate:
  `check.isStrictNonNil`. Open:
  - `any` and the empty interface literal are exempt, as `error` is. A named
    interface type declared in a strict file is strict.
  - Use check (spec part 03, "Use of a nullable variable"): a local variable
    or parameter of nullable type must be proven non-nil before a selector, a
    dereference, an index, or a call. A value assigned from a proven non-nil
    expression needs no check. Tests: `types2/testdata/strict/use.go`.
    Other expressions (`os.Stdout.Close()`, `f().x`, `req.URL.Path`, a
    nullable field, call result, or package variable) are not tracked: a use
    that needs a value gives the `NilWarning` once ("may be nil; assign it to a
    variable and check it != nil"), also where the operand is evaluated twice
    (`x.f += 1`, `strictUsed`), unless the facts prove it. A function that
    contains `goto` tracks nothing (`noFlow`), so every use of a nullable value
    there is that warning, even after a nil check. A label is a target of a
    `goto`, so the statements after it are reachable and checked (`flowLabel`);
    `noFlow` is per function body, so a `goto` in the enclosing function does
    not revive a label in a function literal. Tests: `strict/use2.go`
    (`gotoUse`, `gotoOnly`, `labelAfterReturn`, `literalLabel`).
  - A type-parameter value is nullable when stored in a strict interface. It
    needs a nil check first.
  - Method calls on an interface: a nullable local or parameter is an error
    (the selector is a use), a field or call result is the `NilWarning`, and so
    is a method promoted from an embedded nullable interface field
    (`strictEmbedded`). Not checked: a method found through a type-parameter
    constraint (`func f[T io.Reader](t T) { t.Read(nil) }`): a value of type
    `T` is not tracked, and the type argument may be a nullable interface.
    Tests: `strict/use2.go`.
  - A variable whose type has a pointer-receiver method (`type H func()` with
    `func (h *H) Clear()`) is narrowed, unless the body selects a member of it
    anywhere (`h.Clear()` takes `&h` and may set it to nil; the scan is by
    name, so a field selector counts too, and only matters for such a type).
    Such a selector does not read the variable, so it needs no nil check. It
    counts as taking the address for `quietVar` (`addrRecv`). Tests:
    `strict/samepkg/facts.go`.
  - Generic function instances take their strictness from the use site, not
    the declaration.
  - Written off: a named type from a non-strict package, such as `io.Reader`,
    stays nullable in a strict file (spec decision 5).

## Review follow-ups (2026-11-30)

From `/review-changes` on the tagged-enum work. Fixed in this pass: enum
conversion between different enums, v2 pointer-receiver payload methods,
`,string` enum null handling, duplicate/non-identifier/oversized variant names
in `internal/enumtag`, v1 decode error offsets, multi-pointer `Some` null
detection, v1 counting of members and payload elements before they are
decoded (a rejected hostile value is no longer buffered), the v1 `omitempty`
Option check precomputed per field, and target-unchanged decode tests for json
(both engines), xml and gob.

Still open (not correctness blockers):

- Perf: `encoding/xml` calls `enumtag.Variants` per value (uncached).
- `payloadBase` locates a payload by first occurrence, so a repeated identical
  payload can make a decode error point at an earlier one. Error metadata only.

