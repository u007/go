//go:strict

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Strict code uses the function facts of its own package: the bodies that a
// strict body may call are checked before it, whatever the order of the
// declarations and files.

package samepkg

import (
	"io"
	"os"
)

// A helper declared below its caller that never returns narrows.
func narrowBelow(name string) {
	f, _ := os.Open(name)
	if f == nil {
		die("no file")
	}
	f.Close()
}

func die(msg string) { panic(msg) }

// So do a function and a method of a non-strict file.
func narrowLib(name string, l L) {
	f, _ := os.Open(name)
	if f == nil {
		Exit("no file")
	}
	f.Close()
	g, _ := os.Open(name)
	if g == nil {
		l.Exit()
	}
	g.Close()
}

// A helper that may return does not narrow.
func noNarrow(name string) {
	f, _ := os.Open(name)
	if f == nil {
		maybeDie(true)
	}
	f /* ERROR "strict: f may be nil here" */ .Close()
}

func maybeDie(c bool) {
	if c {
		panic("die")
	}
}

// A cycle of calls proves nothing: neither function is known to never return.
func noNarrowCycle(name string) {
	f, _ := os.Open(name)
	if f == nil {
		ping()
	}
	f /* ERROR "strict: f may be nil here" */ .Close()
}

func ping() { pong() }
func pong() { ping() }

// A result that is never nil needs no check; one that may be nil warns.
func results() {
	Reader().Read(nil)
	Maybe /* ERROR "strict: warning: Maybe(false) (value of interface type io.Reader) may be nil" */ (false).Read(nil)
	_ = newErr().Error()
}

type myErr struct{}

func (myErr) Error() string { return "err" }

func newErr() error { return myErr{} }

// An argument that may be nil for a dereferenced parameter warns.
func params() {
	Use(nil /* ERROR "strict: warning: Use panics if its parameter r is nil" */)
	Use(Maybe /* ERROR "strict: warning: Use panics if its parameter r is nil" */ (true))
	Use(Reader())
}

// The missing return check is the language's own: a call of a function that
// never returns does not end a body.
func missing() int {
	die("missing")
} /* ERROR "missing return" */

// A result of a call with several results is proven if it is never nil.
func pairs() {
	r, err := Pair()
	r.Read(nil)
	_ = err
	m, _ := MaybePair()
	m /* ERROR "strict: m may be nil here" */ .Read(nil)
	var n io.Reader
	n, err = Pair()
	n.Read(nil)
}

// The facts of a function of a non-strict file that returns a result of
// another function, or of a cycle of calls, are known.
func chains() {
	Chain().Read(nil)
	CycA(1).Read(nil)
	CycB(1).Read(nil)
	CycNil /* ERROR "strict: warning: CycNil(1) (value of interface type io.Reader) may be nil" */ (1).Read(nil)
}

type box struct{ s []*Impl }

// A function that may zero the elements of its argument, which must not be
// nil, warns, unless the argument is a new value or gets the result.
func zeroed(s []*Impl, b box, n []int) {
	s = Drop(s)
	b.s = DropVia(b.s)
	_ = Drop(s /* ERROR "strict: warning: Drop may leave nil elements in s" */)
	t := DropVia(s /* ERROR "strict: warning: DropVia may leave nil elements in s" */)
	s = Drop(t /* ERROR "strict: warning: Drop may leave nil elements in t" */)
	_ = Drop([]*Impl{{}})
	_ = Drop(n)
}

// A variable whose type has a pointer-receiver method is narrowed like any
// other, unless the function body selects a member of it anywhere (a call of
// h.Clear takes &h and may set h to nil), in a loop, before or after the
// check, or in a function literal. Such a call does not read h, so it needs no
// check itself.
func ptrNarrow(h H, c bool) {
	if h != nil {
		h()
	}
	if c {
		h /* ERROR "strict: h may be nil here" */ ()
	}
}

func ptrMethod() {
	h := GetH()
	h.Clear()
	_ = h.Clear
	if h != nil {
		h.Clear()
		h /* ERROR "strict: h may be nil here" */ ()
	}
}

func ptrAfter() {
	h := GetH()
	if h != nil {
		h /* ERROR "strict: h may be nil here" */ ()
	}
	h.Set(nil)
}

func ptrLoop() {
	h := GetH()
	for range 2 {
		if h != nil {
			h /* ERROR "strict: h may be nil here" */ ()
		}
		h.Clear()
	}
}

func ptrLit(h H) {
	if h != nil {
		h /* ERROR "strict: h may be nil here" */ ()
		go func() { h.Clear() }()
	}
}

// Another variable of the same type is narrowed.
func ptrOther(h H) {
	g := GetH()
	g.Clear()
	if h != nil && g != nil {
		h()
		g /* ERROR "strict: g may be nil here" */ ()
	}
}

// A pointer receiver of a nullable pointer variable is still checked.
func ptrPointer() {
	h := GetHP()
	h /* ERROR "strict: h may be nil here" */ .Clear()
	if h != nil {
		h.Clear()
	}
}

// A deferred variable that a pointer-receiver method may set to a function
// that recovers is not quiet, so SetDefer may return; QuietDefer never does.
func deferSet() {
	f, _ := os.Open("x")
	if f == nil {
		SetDefer()
	}
	f /* ERROR "strict: f may be nil here" */ .Close()
}

func deferQuiet() {
	f, _ := os.Open("x")
	if f == nil {
		QuietDefer()
	}
	f.Close()
}

// A function literal that initialises a package variable is checked like a
// strict body: the functions it calls are checked first.
var litUse = func() { RLit().Read(nil) }

var hook = RVar

var fields = struct{ f func() io.Reader }{RField}

func apply(f func() io.Reader) io.Reader { return f() }

// The callee of a call is a declared function, whatever the form of the call.
func forms(o *Outer) {
	RGen[int](0).Read(nil)
	RGen(0).Read(nil)
	o.Make().Read(nil)
	(*Inner).Make(&o.Inner).Read(nil)
	MT.Make2(MT{}).Read(nil)
	RVar().Read(nil)
}

// A call of a variable of function type has no known callee, so nothing is
// known, even if the variable is bound once to a method value.
func unknown() {
	m := MT{}.Make2
	m /* ERROR "strict: warning: m() (value of interface type io.Reader) may be nil" */ ().Read(nil)
	hook /* ERROR "strict: warning: hook() (value of interface type io.Reader) may be nil" */ ().Read(nil)
	fields /* ERROR "strict: warning: fields.f() (value of interface type io.Reader) may be nil" */ .f().Read(nil)
	apply /* ERROR "strict: warning: apply(RApply) (value of interface type io.Reader) may be nil" */ (RApply).Read(nil)
}

// A cycle through a strict body: Start returns what Back returns, and Back is
// checked with the facts of Start before its own are known, so it warns,
// although Start never returns nil once Back is checked.
func Back(n int) io.Reader {
	Start /* ERROR "strict: warning: Start(n) (value of interface type io.Reader) may be nil" */ (n).Read(nil)
	return Impl{}
}

func afterBack() {
	Start(1).Read(nil)
}

// A function of a non-strict file that returns the result of a function
// declared below it.
func freeUse() {
	Free().Read(nil)
}

func earlyUse() {
	Early().Read(nil)
}

// A store of the zero value into an element of a slice parameter zeroes the
// argument; a parameter that gets a new slice first does not.
func zeroStores(s []*Impl) {
	s = Pop(s)
	_ = Fresh(s)
	Wipe(s /* ERROR "strict: warning: Wipe may leave nil elements in s" */)
}

// Slot is a struct whose zero value is not valid: it has a pointer field.
type Slot struct {
	p *Impl
	n int
}

// A store of the zero value of a struct or an array zeroes the argument too,
// unless the body changes that value first.
func zeroSlots(s []Slot) {
	KeepSlot(s)
	WipeSlot(s /* ERROR "strict: warning: WipeSlot may leave nil elements in s" */)
}

// A method that dereferences its receiver needs no warning of its own for a
// receiver that may be nil: a method call uses its operand, which is an error
// for a variable and a warning for another expression, and the receiver of a
// method expression is an argument of a non-nil parameter type.
func receivers(d *D, h Holder) {
	_ = (*D).Get(d)
	_ = (*D).Get(&D{})
	_ = (*D).Get(h /* ERROR "strict: cannot use h.D (variable of type *D) as non-nil *D value in argument to (*D).Get" */ .D)
	_ = (*D).Get(MaybeD /* ERROR "strict: cannot use MaybeD() (value of type *D) as non-nil *D value in argument to (*D).Get" */ ())
	_ = h /* ERROR "strict: warning: h.D (variable of type *D) may be nil" */ .D.Get()
	p := MaybeD()
	_ = (*D).Get(p /* ERROR "strict: cannot use p (variable of type *D) as non-nil *D value in argument to (*D).Get" */)
	_ = p /* ERROR "strict: p may be nil here" */ .Get()
	if p != nil {
		_ = (*D).Get(p)
		_ = p.Get()
	}
}

// Ring is a strict slice type: its elements are not nil. The methods that
// lib.go declares may zero them. Frame embeds it.
type Ring []*Impl

type Frame struct{ Ring }

// A method that may zero the elements of its slice receiver warns where the
// elements must not be nil, also through a pointer, an embedded field and a
// method expression, unless the receiver is a new value. Assigning the result
// back is no exemption.
func recvZero(r Ring, p *Ring, f Frame, g func() Ring) {
	r.Len()
	r /* ERROR "strict: warning: Wipe may leave nil elements in r (it clears elements of its receiver)" */ .Wipe()
	r /* ERROR "strict: warning: WipeVia may leave nil elements in r" */ .WipeVia()
	r /* ERROR "strict: warning: WipePtr may leave nil elements in r" */ .WipePtr()
	p /* ERROR "strict: warning: Wipe may leave nil elements in p" */ .Wipe()
	p /* ERROR "strict: warning: WipePtr may leave nil elements in p" */ .WipePtr()
	f /* ERROR "strict: warning: Wipe may leave nil elements in f" */ .Wipe()
	f /* ERROR "strict: warning: Wipe may leave nil elements in f.Ring" */ .Ring.Wipe()
	Ring.Wipe(r /* ERROR "strict: warning: Wipe may leave nil elements in r (it clears elements of its receiver)" */)
	(*Ring).WipePtr(& /* ERROR "strict: warning: WipePtr may leave nil elements in &r" */ r)
	Ring{{}}.Wipe()
	g().Wipe()
	(&Ring{{}}).WipePtr()
	r.Drop()
}

// A method that passes its receiver on, directly or through its address, may
// zero it too.
func (r Ring) outer() {
	r /* ERROR "strict: warning: Wipe may leave nil elements in r" */ .Wipe()
}

// A function that may zero the elements of the slice that its pointer
// parameter points at warns where the elements must not be nil, unless the
// argument is the address of a composite literal.
func ptrZero(x []*Impl, p *[]*Impl, b box, n []int) {
	WipeP(& /* ERROR "strict: warning: WipeP may leave nil elements in the slice that &x points to" */ x)
	WipePVia(& /* ERROR "strict: warning: WipePVia may leave nil elements in the slice that &x points to" */ x)
	WipeP(p /* ERROR "strict: warning: WipeP may leave nil elements in the slice that p points to (it clears elements of the slice that its parameter p points to)" */)
	WipeP(& /* ERROR "strict: warning: WipeP may leave nil elements in the slice that &b.s points to" */ b.s)
	WipePAddr(x /* ERROR "strict: warning: WipePAddr may leave nil elements in x" */)
	WipeP(&[]*Impl{{}})
	Reslice(&x)
	Push(&x, &Impl{})
	Push(p, &Impl{})
	Reset(& /* ERROR "strict: warning: Reset may leave nil elements in the slice that &x points to" */ x)
	_ = n
}
