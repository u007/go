// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file is not strict: it plays a library inside the package. Its file
// sorts after facts.go, so its bodies are checked first only because the
// strict bodies call them.

package samepkg

import "io"

// Use dereferences r.
func Use(r io.Reader) { r.Read(nil) }

// Exit never returns.
func Exit(msg string) { panic(msg) }

type Impl struct{}

func (Impl) Read([]byte) (int, error) { return 0, nil }

// Reader never returns nil.
func Reader() io.Reader { return Impl{} }

// Maybe returns nil on one path.
func Maybe(c bool) io.Reader {
	if c {
		return nil
	}
	return Impl{}
}

type L struct{}

// Exit never returns.
func (L) Exit() { panic("exit") }

// Pair never returns a nil result 0; MaybePair may.
func Pair() (io.Reader, error) { return Impl{}, nil }

func MaybePair() (io.Reader, error) { return nil, nil }

// Chain returns the result of a helper declared below it.
func Chain() io.Reader { return chained() }

func chained() io.Reader { return Impl{} }

// CycA and CycB call each other and never return nil; CycNil and cycNil may.
func CycA(n int) io.Reader {
	if n > 0 {
		return CycB(n)
	}
	return Impl{}
}

func CycB(n int) io.Reader { return CycA(n - 1) }

func CycNil(n int) io.Reader {
	if n > 0 {
		return cycNil(n)
	}
	return nil
}

func cycNil(n int) io.Reader { return CycNil(n - 1) }

// Drop zeroes the elements of s that it removes; DropVia passes s to it.
func Drop[S ~[]E, E any](s S) S { clear(s[1:]); return s[:1] }

func DropVia[S ~[]E, E any](s S) S { return Drop(s) }

// H has a method that sets its receiver to nil.
type H func()

func (h *H) Clear() { *h = nil }

func (h *H) Set(f H) { *h = f }

func GetHP() *H { return nil }

func recovers() { recover() }

// SetDefer defers a variable that Set may bind to a function that recovers,
// so it may return. QuietDefer defers a variable of the same type that is
// bound once, so it never returns.
func SetDefer() {
	var h H = func() {}
	h.Set(recovers)
	defer h()
	panic("x")
}

func QuietDefer() {
	var h H = func() {}
	defer h()
	panic("x")
}

func GetH() H { return func() {} }

// Forms of calls: each result is never nil.
func RVar() io.Reader { return Impl{} }

func RLit() io.Reader { return Impl{} }

func RGen[T any](v T) io.Reader { return Impl{} }

func RApply() io.Reader { return Impl{} }

func RField() io.Reader { return Impl{} }

type Inner struct{}

func (*Inner) Make() io.Reader { return Impl{} }

type Outer struct{ Inner }

type MT struct{}

func (MT) Make2() io.Reader { return Impl{} }

// Start is non-strict: it calls Back, which is strict and calls it back.
func Start(n int) io.Reader {
	if n > 0 {
		return Back(n - 1)
	}
	return Impl{}
}

// Free calls a function that is declared below it.
func Free() io.Reader { return freeBelow() }

func freeBelow() io.Reader { return Impl{} }

// Pop and Wipe set elements of s to the zero value; Fresh gets a new slice.
func Pop[S ~[]E, E any](s S) S { s[len(s)-1] = *new(E); return s[:len(s)-1] }

func Wipe(s []*Impl) { s[0] = nil }

// WipeSlot stores the zero value of a struct in an element of its parameter.
func WipeSlot(s []Slot) { var zero Slot; s[0] = zero }

// KeepSlot stores a struct that it changed.
func KeepSlot(s []Slot) { var zero Slot; zero.n = 1; s[0] = zero }

func Fresh(s []*Impl) []*Impl { s = make([]*Impl, 1); clear(s); return s }

// D has a method that dereferences its receiver.
type D struct{ n int }

func (d *D) Get() int { return d.n }

// Holder and MaybeD give strict code a pointer to D that may be nil: the
// pointer types of this file are not strict.
type Holder struct{ D *D }

func MaybeD() *D { return nil }

// The methods of Ring, which facts.go declares, may zero its elements.
func (r Ring) Wipe() { clear(r) }

func (r Ring) WipeVia() { r.Wipe() }

func (r Ring) Len() int { return len(r) }

func (r *Ring) WipePtr() { clear(*r) }

func (r *Ring) Drop() { *r = (*r)[1:] }

// WipeP clears the elements of the slice that p points to; WipePVia passes p on.
func WipeP(p *[]*Impl) { clear(*p) }

func WipePVia(p *[]*Impl) { WipeP(p) }

func WipePAddr(s []*Impl) { WipeP(&s) }

// Reslice and Push only drop and add elements that they are given.
func Reslice(p *[]*Impl) { *p = (*p)[1:] }

func Push(p *[]*Impl, v *Impl) { *p = append(*p, v) }

// Reset sets *p to a new slice, which may hold nil elements.
func Reset(p *[]*Impl) { *p = make([]*Impl, 2) }
