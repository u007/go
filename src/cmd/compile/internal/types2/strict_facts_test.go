// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package types2

import (
	"cmd/compile/internal/syntax"
	"fmt"
	"math/bits"
	"strings"
	"testing"
)

// unsafeImporter imports only the package unsafe.
type unsafeImporter struct{}

func (unsafeImporter) Import(path string) (*Package, error) {
	if path != "unsafe" {
		return nil, fmt.Errorf("no package %q", path)
	}
	return Unsafe, nil
}

// TestFuncFacts checks the facts that the checker computes for the functions
// of a package. A missing fact is sound; a wrong one is not, so each fact has
// cases where it must not hold.
func TestFuncFacts(t *testing.T) {
	const src = `
package p

import "unsafe"

type T struct{ N int }

type E struct{}

func (*E) Error() string { return "" }

var c bool

func New() *T { return &T{} }
func NewB() *T { return new(T) }
func Wrap() *T { return New() }
func Recurse(n int) *T { if n == 0 { return &T{} }; return Recurse(n - 1) }
func Boxed() error { var p *E; return p }
func Lit() func() { return func() {} }
func (t *T) Fresh() *T { return &T{N: t.N} }
func Pair() (*T, *T) { return &T{}, nil }
func Pair2() (*T, *T) { return Pair() }

func Maybe() *T { if c { return &T{} }; return nil }
func Recovers() *T { defer func() { recover() }(); return &T{} }
func Named() (t *T) { t = &T{}; return }
func (t *T) Self() *T { return t }
func Any[P any](v P) any { return v }
func Mutual() *T { return mutual() }
func mutual() *T { if c { return nil }; return Mutual() }
func Var() *T { f := New; return f() }

func Fail() { panic(0) }
func FailVia() { Fail() }
func Spin() { for {} }
func Block() { select {} }
func Loop() { L: goto L }
func Int() int { panic(0) }
func (t *T) Stop() { FailVia() }

func Deferred() { defer println(); panic(0) }
func Early() { if c { return }; panic(0) }
func Inner() { func() { return }(); panic(0) }
func Lit2() { f := func() { panic(0) }; f() }
func DeferLit() { defer func() { recover() }(); panic(0) }
func DeferVia() { defer rec(); panic(0) }
func DeferVar(f func()) { defer f(); panic(0) }
func DeferIface(i I) { defer i.M(); panic(0) }
func DeferIfaceVal(i I) { f := i.M; defer f(); panic(0) }
func DeferIfaceField(s struct{ I }) *T { defer s.M(); return &T{} }
func DeferDone() { defer done(); panic(0) }
func DeferPlain() *T { defer done(); return &T{} }
func DeferNamed() (t *T) { defer done(); return &T{} }
func DeferRec() *T { defer rec(); return &T{} }
func rec() { recover() }
func Quiet() func() { return func() {} }
func QuietFn() func() { return done }
func QuietVia() (int, func()) { return 0, Quiet() }
func QuietPair() (int, func()) { return QuietVia() }
func Loud() func() { return func() { recover() } }
func LoudFn() func() { return rec }
func LoudVar(f func()) func() { return f }
func LoudVia() func() { return Loud() }
func QuietRet() func() { f := Quiet(); return f }
func QuietRetLit() (int, func()) { f := func() {}; return 0, f }
func LoudRetNamed() (f func()) { f = done; return f }
func LoudRet() func() { f := Loud(); return f }
func LoudRetTwice() func() { f := Quiet(); if c { f = Loud() }; return f }
func LoudRetParam(f func()) func() { if c { f = Quiet() }; return f }
func LoudRetSwitch(x any) func() { switch f := x.(type) { case func(): if c { f = Quiet() }; return f }; return nil }
func DeferParam(f func()) { if c { f = Quiet() }; defer f(); panic(0) }
func DeferMap(m map[int]func()) { f := Quiet(); f, _ = m[0]; defer f(); panic(0) }
func DeferQuiet() { f := Quiet(); defer f(); panic(0) }
func DeferPair() { _, f := QuietPair(); defer f(); panic(0) }
func DeferLitVar() { f := func() {}; defer f(); panic(0) }
func DeferLoud() { f := Loud(); defer f(); panic(0) }
func DeferTwice() { f := Quiet(); if c { f = Loud() }; defer f(); panic(0) }
func DeferAddr() { f := Quiet(); g := &f; *g = Loud(); defer f(); panic(0) }
func DeferClosure() { f := Quiet(); func() { f = Loud() }(); defer f(); panic(0) }
func DeferRange(fs []func()) { for _, f := range fs { defer f() }; panic(0) }
func done() {}

type I interface{ M() }

func Star(p *int) int { return *p }
func Field(p *T) { p.N = 1 }
func Iface(i I) { i.M() }
func Call(f func()) { f() }
func Second(n int, p *T) int { n++; return p.N + n }
func Arr(p *[2]int) int { return p[0] }
func Pass(q *T) { Field(q) }
func DeferLate(p *T) { defer late(); p.N = 1 }
func DeferLateRec(p *T) { defer lateRec(); p.N = 1 }
func late() {}
func lateRec() { recover() }
func Cond(p *T) int { if p.N > 0 { return 1 }; return 0 }
func Range(p *T) { for i := 0; i < p.N; i++ {} }
func Over(p *T) { for range p.N {} }

func Checked(p *T) int { if p == nil { return 0 }; return p.N }
func Later(p *T) int { if c { return 0 }; return p.N }
func InLit(p *T) { func() { _ = p.N }() }
func Defer(p *T) { defer println(); _ = p.N }
func AndAnd(p *T) bool { return p != nil && p.N > 0 }
func PtrMethod(p *T) { _ = p.Self() }
func Reassign(p *T) int { p = New(); return p.N }
func Addr(p *T) int { q := &p; _ = q; return p.N }
func Shadow(p *T) { if p := New(); p.N > 0 {} }
func Recur(p *T) { Recur(p) }
func (t *T) Get() int { return t.N }
func (t T) Val() int { return t.N }
func ViaPtr(p *T) int { return p.Get() }
func ViaVal(p *T) int { return p.Val() }
func ViaSelf(p *T) { _ = p.Self().N }
func After(p *T) int { if c { println() }; for range 3 {}; return p.N }
func AfterGoto(p *T) int { if c { goto L }; return p.N; L: return 0 }
func AfterPanic(p *T) int { if c { panic(0) }; return p.N }
func AfterLit(p *T) int { if c { func() { return }() }; return p.N }
func AfterUse(p *T) int { if c { p = nil }; return p.N }
func DeferP(p *T) { defer rec(); _ = p.N }
func DeferArg(p *T) { defer Field(p); if p == nil { return } }
func DeferAfter(p *T) { defer done(); _ = p.N }

type B struct{ arr [4]int }
func (*B) M() {}
type H func()
func (h *H) Clear() { *h = nil }
func BoxPass(p *B) { Iface(p) }
func LenArr(p *B) int { return len(p.arr) }
func RangeArr(p *B) { for i := range p.arr { _ = i } }
func RangeArrVal(p *B) { for _, v := range p.arr { _ = v } }
func RangePtr(p *[2]int) { for range p {} }
func ValRecv(x H) { x.Clear() }
func DeferIfaceRes(i I) *T { defer i.M(); return &T{} }
func Zero(s []*T) { clear(s) }
func ZeroTail(s []*T, n int) []*T { s = s[:n]; clear(s[n:cap(s)]); return s }
func ZeroSecond(n int, s []*T) { clear((s[n:])) }
func ZeroVia(s []*T) { Zero(s[1:]) }
func ZeroGen[S ~[]E, E any](s S) { clear(s) }
func ZeroCycA(s []*T) { ZeroCycB(s) }
func ZeroCycB(s []*T) { if c { ZeroCycA(s) }; clear(s) }
func ZeroRec(s []*T) { if c { ZeroRec(s) } }
func ZeroMap(m map[int]*T) { clear(m) }
func ZeroLocal(s []*T) { t := make([]*T, 1); clear(t) }
func ZeroShadow(s []*T) { { s := []*T{}; clear(s) } }
func ZeroElem(s [][]*T) { clear(s[0]) }
func ZeroNil(s []*T) { s[0] = nil }
func ZeroNilSecond(n int, s []*T) { s[n] = nil }
func ZeroNew[S ~[]E, E any](s S) S { s[len(s)-1] = *new(E); return s[:len(s)-1] }
func ZeroNewSub(s []*T) { s[1:][0] = nil }
func ZeroNewVia(s []*T) { ZeroNil(s) }
func ZeroSliceElem(s [][]*T) { s[0] = nil }
func ZeroVar[S ~[]E, E any](s S) S { var zero E; s[0] = zero; return s }
func ZeroVarPtr(s []*T) { var zero *T; s[0] = zero }
func ZeroVarWritten[S ~[]E, E any](s S, v E) { var zero E; zero = v; s[0] = zero }
func ZeroVarLate[S ~[]E, E any](s S, v E) { var zero E; s[0] = zero; zero = v }
func ZeroVarAddr[E any](s []E, v E) { var zero E; p := &zero; *p = v; s[0] = zero }
func ZeroVarInit(s []*T) { zero := New(); s[0] = zero }
func ZeroVarStruct(s []T) { var zero T; zero.N = 1; s[0] = zero }
func ZeroVarParam(s []*T, zero *T) { s[0] = zero }
func ZeroStoreNew(s []*T) { s[0] = &T{} }
func ZeroStoreArr(a [2]*T) { a[0] = nil }
func ZeroStoreMap(m map[int]*T) { m[0] = nil }
func ZeroStoreLocal(s []*T) { t := make([]*T, 1); t[0] = nil; _ = s }
func ZeroStoreElem(s [][]*T) { s[0][0] = nil }
func ZeroReassign(s []*T) { s = make([]*T, 1); clear(s) }
func ZeroReassignLate(s []*T) { clear(s); s = nil }
func ZeroReassignStore(s []*T) { s = make([]*T, 1); s[0] = nil }
func ZeroReassignDefine(s []*T) { s, n := make([]*T, 1), 0; _ = n; clear(s) }
func ZeroReassignOther(s, t []*T) { s = t; clear(s) }
func ZeroReassignSecond(s, t []*T) { t = make([]*T, 1); clear(s); clear(t) }
func ZeroDelete[S ~[]E, E any](s S, i, j int) S { n := len(s); s = append(s[:i], s[j:]...); clear(s[len(s):n]); return s }
func ZeroAppend(s []*T) []*T { s = append(s[:1], nil); clear(s); return s }
func ZeroAppendNew(s []*T) { s = append([]*T{}, s...); clear(s) }
type PS []*T
func (p *PS) Set(t PS) { *p = t }
func ZeroReassignLit(s, t []*T) { func() { s = t }(); clear(s) }
func ZeroReassignLitDeep(s, t []*T) { func() { func() { s = t }() }(); clear(s) }
func ZeroReassignLitLate(s, t []*T) { clear(s); func() { s = t }() }
func ZeroReassignAddr(s, t []*T) { p := &s; *p = t; clear(s) }
func ZeroReassignAddrLate(s, t []*T) { clear(s); p := &s; *p = t }
func ZeroReassignRecv(s, t PS) { s.Set(t); clear(s) }
func ZeroLitRead(s []*T) { func() { _ = s }(); clear(s) }
func ZeroLitRooted(s []*T) { func() { s = s[1:] }(); clear(s) }
func ZeroLitShadow(s, t []*T) { func() { s := t; _ = s }(); clear(s) }
type Q struct{ P *T; N int }
func (q *Q) Set() { q.P = New() }
func ZeroStructVar(s []Q) { var zero Q; s[0] = zero }
func ZeroStructTwice(s []Q) { var zero Q; s[0] = zero; s[1] = zero }
func ZeroStructPair(s []Q) { var zero Q; s[0], s[1] = zero, zero }
func ZeroArrayVar(s [][2]*T) { var zero [2]*T; s[0] = zero }
func ZeroStructField(s []Q) { var zero Q; zero.N = 1; s[0] = zero }
func ZeroStructFieldLate(s []Q) { var zero Q; s[0] = zero; zero.N = 1 }
func ZeroStructAddr(s []Q) { var zero Q; p := &zero.P; *p = New(); s[0] = zero }
func ZeroStructMeth(s []Q) { var zero Q; zero.Set(); s[0] = zero }
func ZeroStructMethVal(s []Q) { var zero Q; f := zero.Set; f(); s[0] = zero }
func ZeroStructWhole(s []Q, q Q) { var zero Q; zero = q; s[0] = zero }
func ZeroStructClosure(s []Q) { var zero Q; f := func() { zero.P = New() }; f(); s[0] = zero }
func ZeroStructBoxed(s []any) { var zero Q; s[0] = zero }
func ZeroStructLocal(s []Q) { t := make([]Q, 1); var zero Q; t[0] = zero; _ = s }
func ZeroArrayIdx(s [][2]*T) { var zero [2]*T; zero[0] = New(); s[0] = zero }
func ZeroArraySlice(s [][2]*T) { var zero [2]*T; copy(zero[:], []*T{New(), New()}); s[0] = zero }
func ZeroArrayAddr(s [][2]*T) { var zero [2]*T; p := &zero; p[0] = New(); s[0] = zero }
type L []*T
func (l L) RClear() { clear(l) }
func (l L) RTail() { clear(l[1:]) }
func (l L) RNil() { l[0] = nil }
func (l L) RNew() { l[0] = *new(*T) }
func (l L) RVar() { var z *T; l[0] = z }
func (l L) RVia() { Zero(l) }
func (l L) RViaRecv() { l.RClear() }
func (l L) RViaTail() { l[1:].RClear() }
func (l L) RReassign() { l = make(L, 1); clear(l) }
func (l L) RAddr() { p := &l; _ = p; clear(l) }
func (l L) RRead() int { return len(l) }
func (l L) RParam(s []*T) { clear(s) }
func (l L) RStore() { l[0] = New() }
func (l *L) RPtr() { clear(*l) }
func (l *L) RPtrVia() { l.RClear() }
func (l *L) RPtrNil() { *l = nil }
var glob L
func (l *L) RPtrGlobal() { *l = glob }
func (l *L) RPtrGiven(m L) { *l = m }
func (l L) RViaPtrMeth() { l.RPtr() }
func (l L) RViaAddr() { (&l).RPtr() }
func (l L) RExpr() { L.RClear(l) }
type W struct{ L }
func (w W) RField() { w.RClear() }
func (w W) RFieldSlice() { clear(w.L) }
func PtrClear(p *[]*T) { clear(*p) }
func PtrTail(p *[]*T) { clear((*p)[1:]) }
func PtrNil(p *[]*T) { (*p)[0] = nil }
func PtrNew(p *[]*T) { (*p)[0] = *new(*T) }
func PtrVar(p *[]*T) { var z *T; (*p)[0] = z }
func PtrVia(p *[]*T) { Zero(*p) }
func PtrPass(p *[]*T) { PtrClear(p) }
func PtrGen[S ~[]E, E any](p *S) { clear(*p) }
func PtrSecond(n int, p *[]*T) { (*p)[n] = nil }
func PtrAssign(p *[]*T) { *p = make([]*T, 1) }
func PtrAssignOther(p *[]*T, t []*T) { *p = t }
func PtrAssignLocal(p *[]*T) { u := make([]*T, 1); *p = u }
func PtrAssignReassigned(p *[]*T, t []*T) { t = make([]*T, 1); *p = t }
func PtrAssignLit(p *[]*T) { *p = []*T{New()} }
func PtrPush(p *[]*T, v *T) { *p = append(*p, v) }
func PtrPushSlice(p *[]*T, t []*T) { *p = append(*p, t...) }
func PtrPushZero(p *[]*T) { var z *T; *p = append(*p, z) }
func PtrPushNew(p *[]*T) { *p = append(*p, *new(*T)) }
func PtrAppendNil(p *[]*T) { *p = append(*p, nil) }
func PtrReassign(p, q *[]*T) { p = q; clear(*p) }
func PtrReslice(p *[]*T) { *p = (*p)[1:] }
func PtrDelete(p *[]*T, i, j int) { *p = append((*p)[:i], (*p)[j:]...) }
func PtrNilSlice(p *[]*T) { *p = nil }
func PtrRead(p *[]*T) int { return len(*p) }
func PtrStoreNew(p *[]*T) { (*p)[0] = New() }
func PtrLocal(p *[]*T) { s := make([]*T, 1); clear(s); _ = p }
func PtrMap(p *map[int]*T) { clear(*p) }
func PtrArray(p *[2]*T) { p[0] = nil }
func PtrStruct(p *struct{ s []*T }) { clear(p.s) }
func PtrViaAddr(s []*T) { PtrClear(&s) }
func PtrViaAddrLate(s []*T) { s = make([]*T, 1); PtrClear(&s) }
func PtrViaRecv(s L) { s.RPtr() }
func PtrNotAddr(s []*T) { PtrRead(&s) }
func SizeofP(p *B) uintptr { return unsafe.Sizeof(*p) }
func OffsetofP(p *B) uintptr { return unsafe.Offsetof(p.arr) }
func AlignofP(p *B) uintptr { return unsafe.Alignof(*p) }
`
	f, err := syntax.Parse(syntax.NewFileBase("p.go"), strings.NewReader(src), nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg := NewPackage("p", "p")
	if err := NewChecker(&Config{Importer: unsafeImporter{}}, pkg, nil).Files([]*syntax.File{f}); err != nil {
		t.Fatal(err)
	}
	r0 := factResult
	for name, want := range map[string]uint64{
		"New":     r0,
		"NewB":    r0,
		"Wrap":    r0,
		"Recurse": r0,
		"Boxed":   r0,
		"Lit":     r0,
		"Fresh":   r0,
		"Pair":    r0,
		"Pair2":   r0,

		"Maybe":    0,
		"Recovers": 0,
		"Named":    0,
		"Self":     0,
		"Any":      0,
		"Mutual":   0,
		"mutual":   0,
		"Var":      0,

		"Fail":    factNoReturn,
		"FailVia": factNoReturn,
		"Spin":    factNoReturn,
		"Block":   factNoReturn,
		"Loop":    factNoReturn,
		"Int":     factNoReturn | r0, // vacuous: it never returns
		"Stop":    factNoReturn,

		"Deferred": factNoReturn, // println does not recover
		"Early":    0,
		"Inner":    factNoReturn, // the return is the literal's
		"Lit2":     0,

		"DeferLit":        0,
		"DeferVia":        0,
		"DeferVar":        0,
		"DeferIface":      0, // an implementation may recover
		"DeferIfaceRes":   factResult,
		"DeferIfaceVal":   0,
		"DeferIfaceField": factResult,
		"DeferDone":       factNoReturn,
		"DeferPlain":      r0,
		"DeferNamed":      0, // a deferred call may change a named result
		"DeferRec":        0,

		"DeferQuiet":   factNoReturn,
		"DeferPair":    factNoReturn,
		"DeferLitVar":  factNoReturn,
		"DeferLoud":    0,
		"DeferParam":   0,
		"DeferMap":     0,
		"DeferTwice":   0,
		"DeferAddr":    0,
		"DeferClosure": 0,
		"DeferRange":   0,
	} {
		obj := pkg.Scope().Lookup(name)
		if obj == nil {
			obj, _, _ = LookupFieldOrMethod(NewPointer(pkg.Scope().Lookup("T").Type()), false, pkg, name)
		}
		if got := FuncFacts(obj.(*Func)) &^ (factNoRecover | factRecv | (factParam - factFuncResult)); got != want {
			t.Errorf("%s: facts %#b, want %#b", name, got, want)
		}
	}
	p0 := factParam
	for name, want := range map[string]uint64{
		"Star":         p0,
		"Field":        p0,
		"DeferLate":    p0,
		"DeferLateRec": 0,
		"Iface":        p0,
		"Call":         p0,
		"Second":       p0 << 1,
		"Arr":          p0,
		"Pass":         p0,
		"Cond":         p0,
		"Range":        p0,
		"Over":         p0,

		"SizeofP": 0, "OffsetofP": 0, "AlignofP": 0, "BoxPass": 0, "LenArr": 0, "RangeArr": 0, "RangeArrVal": p0, "RangePtr": 0, "ValRecv": 0,
		"Checked":    0,
		"Later":      0,
		"InLit":      0,
		"Defer":      p0, // println does not recover
		"AndAnd":     0,
		"PtrMethod":  0,
		"Reassign":   0,
		"Addr":       0,
		"Shadow":     0,
		"Recur":      0,
		"DeferP":     0,
		"DeferArg":   0,
		"DeferAfter": p0,
		"ViaPtr":     p0,
		"ViaVal":     p0,
		"ViaSelf":    0,
		"After":      p0,
		"AfterGoto":  0,
		"AfterPanic": p0,
		"AfterLit":   p0,
		"AfterUse":   0,
	} {
		if got := FuncFacts(pkg.Scope().Lookup(name).(*Func)) & (factRecv - factParam); got != want {
			t.Errorf("%s: parameter facts %#b, want %#b", name, got, want)
		}
	}
	// A dereference through a call is the use in the callee.
	pass := FuncDerefs(pkg.Scope().Lookup("Pass").(*Func))
	field := FuncDerefs(pkg.Scope().Lookup("Field").(*Func))
	if len(pass) != 1 || len(field) != 1 || pass[0] != field[0] {
		t.Errorf("Pass: dereferences %v, want those of Field, %v", pass, field)
	}
	// A result that is always a function that does not recover.
	f0 := factFuncResult
	for name, want := range map[string]uint64{
		"Quiet": f0, "QuietFn": f0, "QuietVia": f0 << 1, "QuietPair": f0 << 1, "Lit": f0,
		"Loud": 0, "LoudFn": 0, "LoudVar": 0, "LoudVia": 0,
		"QuietRet": f0, "QuietRetLit": f0 << 1,
		"LoudRet": 0, "LoudRetTwice": 0, "LoudRetParam": 0, "LoudRetSwitch": 0, "LoudRetNamed": 0,
	} {
		if got := FuncFacts(pkg.Scope().Lookup(name).(*Func)) & (factParam - factFuncResult); got != want {
			t.Errorf("%s: function result facts %#b, want %#b", name, got, want)
		}
	}
	// A method that dereferences its receiver has factRecv.
	for name, want := range map[string]uint64{"Get": factRecv, "Fresh": factRecv, "Self": 0, "Val": 0} {
		obj, _, _ := LookupFieldOrMethod(NewPointer(pkg.Scope().Lookup("T").Type()), false, pkg, name)
		if got := FuncFacts(obj.(*Func)) & factRecv; got != want {
			t.Errorf("%s: receiver fact %#b, want %#b", name, got, want)
		}
	}
	// A body that calls recover directly has no factNoRecover.
	for name, want := range map[string]bool{"rec": false, "done": true, "Recovers": true} {
		if got := FuncFacts(pkg.Scope().Lookup(name).(*Func))&factNoRecover != 0; got != want {
			t.Errorf("%s: no recover %v, want %v", name, got, want)
		}
	}
	// A parameter whose elements the body may zero.
	z0 := factZero
	for name, want := range map[string]uint64{
		"Zero": z0, "ZeroTail": z0, "ZeroSecond": z0 << 1, "ZeroVia": z0, "ZeroGen": z0, "ZeroCycA": z0, "ZeroCycB": z0,
		"ZeroRec": 0, "ZeroMap": 0, "ZeroLocal": 0, "ZeroShadow": 0, "ZeroElem": 0,
		"ZeroNil": z0, "ZeroNilSecond": z0 << 1, "ZeroNew": z0, "ZeroNewSub": z0, "ZeroNewVia": z0, "ZeroSliceElem": z0,
		"ZeroVar": z0, "ZeroVarPtr": z0,
		"ZeroVarWritten": 0, "ZeroVarLate": 0, "ZeroVarAddr": 0, "ZeroVarInit": 0, "ZeroVarStruct": 0, "ZeroVarParam": 0,
		"ZeroStoreNew": 0, "ZeroStoreArr": 0, "ZeroStoreMap": 0, "ZeroStoreLocal": 0, "ZeroStoreElem": 0,
		"ZeroReassign": 0, "ZeroReassignLate": 0, "ZeroReassignStore": 0, "ZeroReassignDefine": 0, "ZeroReassignOther": 0,
		"ZeroReassignSecond": z0, "ZeroDelete": z0, "ZeroAppend": z0, "ZeroAppendNew": 0,
		"ZeroStructVar": z0, "ZeroStructTwice": z0, "ZeroStructPair": z0, "ZeroArrayVar": z0,
		"ZeroStructField": 0, "ZeroStructFieldLate": 0, "ZeroStructAddr": 0, "ZeroStructMeth": 0, "ZeroStructMethVal": 0,
		"ZeroStructWhole": 0, "ZeroStructClosure": 0, "ZeroStructBoxed": 0, "ZeroStructLocal": 0,
		"ZeroArrayIdx": 0, "ZeroArraySlice": 0, "ZeroArrayAddr": 0,
		"ZeroReassignLit": 0, "ZeroReassignLitDeep": 0, "ZeroReassignLitLate": 0, "ZeroReassignAddr": 0,
		"ZeroReassignAddrLate": 0, "ZeroReassignRecv": 0, "ZeroLitRead": z0, "ZeroLitRooted": z0, "ZeroLitShadow": z0,
		"PtrClear": z0, "PtrTail": z0, "PtrNil": z0, "PtrNew": z0, "PtrVar": z0, "PtrVia": z0, "PtrPass": z0, "PtrGen": z0,
		"PtrSecond": z0 << 1, "PtrAssign": z0, "PtrAssignOther": 0, "PtrAssignLocal": z0, "PtrAssignReassigned": z0,
		"PtrAssignLit": z0, "PtrPush": 0, "PtrPushSlice": 0, "PtrPushZero": z0, "PtrPushNew": z0, "PtrAppendNil": z0, "PtrReassign": z0,
		"PtrReslice": 0, "PtrDelete": 0, "PtrNilSlice": 0, "PtrRead": 0, "PtrStoreNew": 0, "PtrLocal": 0, "PtrMap": 0,
		"PtrArray": 0, "PtrStruct": 0, "PtrViaAddr": z0, "PtrViaAddrLate": z0, "PtrViaRecv": z0, "PtrNotAddr": 0,
	} {
		if got := FuncFacts(pkg.Scope().Lookup(name).(*Func)) &^ (factZero - 1); got != want {
			t.Errorf("%s: zeroed facts %#b, want %#b", name, got, want)
		}
	}
	// A method whose slice receiver the body may zero has factZero for the
	// receiver, parameter maxFactParams.
	zr := factZero << maxFactParams
	for name, want := range map[string]uint64{
		"RClear": zr, "RTail": zr, "RNil": zr, "RNew": zr, "RVar": zr, "RVia": zr, "RViaRecv": zr, "RViaTail": zr,
		"RReassign": 0, "RAddr": 0, "RRead": 0, "RParam": z0, "RStore": 0,
		"RPtr": zr, "RPtrVia": zr, "RPtrNil": 0, "RPtrGlobal": zr, "RPtrGiven": 0, "RViaPtrMeth": zr, "RViaAddr": zr, "RExpr": zr,
		"RField": 0, "RFieldSlice": 0,
	} {
		obj, _, _ := LookupFieldOrMethod(NewPointer(pkg.Scope().Lookup("W").Type()), false, pkg, name)
		if obj == nil {
			obj, _, _ = LookupFieldOrMethod(NewPointer(pkg.Scope().Lookup("L").Type()), false, pkg, name)
		}
		if got := FuncFacts(obj.(*Func)) &^ (factZero - 1); got != want {
			t.Errorf("%s: zeroed facts %#b, want %#b", name, got, want)
		}
	}
	// Each dereferenced parameter has one position, also when a fact is set
	// once its body is checked and again when all bodies are.
	for _, name := range pkg.Scope().Names() {
		if fn, _ := pkg.Scope().Lookup(name).(*Func); fn != nil {
			if n, want := len(FuncDerefs(fn)), bits.OnesCount64(FuncFacts(fn)&(factNoRecover-factParam)); n != want {
				t.Errorf("%s: %d dereference positions, want %d", name, n, want)
			}
		}
	}
}
