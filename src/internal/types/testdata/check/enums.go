// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file is shared by the types2 and go/types checkers.

package p

// Basic non-generic enum: unit and payload variants.
type Shape enum {
	Circle(float64)
	Rectangle(float64, float64)
	Point
}

// Generic enum.
type Option[T any] enum {
	Some(T)
	None
}

// Several payload types, including pointers and a type parameter.
type Tree[T any] enum {
	Leaf
	Node(T, *Tree[T])
}

// Duplicate variant name.
type Bad enum {
	A
	A /* ERROR "duplicate enum variant A" */
}

// An enum must have at least one variant.
type Empty enum /* ERROR "enum type must have at least one variant" */ {}

// The struct tag that carries the variants of an enum is reserved.
type Forged struct {
	_tag uint8 `go:enum:"A:0"` /* ERROR "struct tag key go:enum is reserved for enum types" */
}

// Backward compatibility: "enum" remains an ordinary identifier in every
// position outside the enum type-specification position.
type enum struct{ x int }

type Named enum

func returnsEnum() enum { return enum{} }

var returnsEnumVar = func() enum { return enum{} }

// An enum type is declared at package level: its constructors are.
func localEnum() {
	type L enum /* ERROR "enum type must be declared at package level" */ {
		A(int)
		B
	}
}

// The fields of an enum type are not written by source, and a composite
// literal that sets them is allowed only in the generated constructors.
// Reading a field and the empty literal are allowed.
type Cell struct{ n int }

func (c *Cell) Inc() { c.n++ }

type Slot enum {
	Num(int)
	Arr([2]int)
	Box(Cell)
	Ptr(*Cell)
	Empty
}

func enumFieldWrites(e Slot, p *Slot, w struct{ s Slot }, s []Slot, ch chan int) {
	e /* ERROR "cannot assign to field _tag of enum type Slot" */._tag = 7
	e /* ERROR "cannot assign to field _Num_0 of enum type Slot" */._Num_0 = 1
	e /* ERROR "cannot assign to field _Num_0 of enum type Slot" */._Num_0 += 1
	e /* ERROR "cannot assign to field _Num_0 of enum type Slot" */._Num_0++
	e /* ERROR "cannot assign to field _Num_0 of enum type Slot" */._Num_0--
	(e /* ERROR "cannot assign to field _Num_0 of enum type Slot" */ ._Num_0) = 1
	p /* ERROR "cannot assign to field _tag of enum type Slot" */._tag = 7
	w /* ERROR "cannot assign to field _tag of enum type Slot" */.s._tag = 7
	s /* ERROR "cannot assign to field _tag of enum type Slot" */[0]._tag = 7

	// A target in a multi-assignment, a range clause, or a receive.
	var y int
	e /* ERROR "cannot assign to field _Num_0 of enum type Slot" */._Num_0, y = 1, 2
	y, e /* ERROR "cannot assign to field _Num_0 of enum type Slot" */._Num_0 = 2, 1
	for e /* ERROR "cannot assign to field _Num_0 of enum type Slot" */._Num_0 = range 3 {
	}
	for _, e /* ERROR "cannot assign to field _Num_0 of enum type Slot" */._Num_0 = range []int{1} {
	}
	e /* ERROR "cannot assign to field _Num_0 of enum type Slot" */._Num_0 = <-ch
	_ = y

	// Storage inside a payload belongs to the enum, too.
	e /* ERROR "cannot assign to field _Arr_0 of enum type Slot" */._Arr_0[1] = 1
	e /* ERROR "cannot assign to field _Box_0 of enum type Slot" */._Box_0.n = 1
	e /* ERROR "cannot assign to field _Box_0 of enum type Slot" */._Box_0.n++

	// Taking an address, also the implicit one of a pointer method call.
	_ = &e /* ERROR "cannot take address of field _tag of enum type Slot" */._tag
	_ = &e /* ERROR "cannot take address of field _Num_0 of enum type Slot" */._Num_0
	_ = &(e /* ERROR "cannot take address of field _Num_0 of enum type Slot" */ ._Num_0)
	_ = &e /* ERROR "cannot take address of field _Arr_0 of enum type Slot" */._Arr_0[0]
	_ = &e /* ERROR "cannot take address of field _Box_0 of enum type Slot" */._Box_0.n
	e /* ERROR "cannot take address of field _Box_0 of enum type Slot" */._Box_0.Inc()
	_ = e /* ERROR "cannot take address of field _Box_0 of enum type Slot" */._Box_0.Inc
	_ = &p /* ERROR "cannot take address of field _tag of enum type Slot" */._tag

	// A slice of an array payload aliases it.
	_ = e /* ERROR "cannot slice field _Arr_0 of enum type Slot" */._Arr_0[:]
	_ = e /* ERROR "cannot slice field _Arr_0 of enum type Slot" */._Arr_0[0:1:2]
	_ = p /* ERROR "cannot slice field _Arr_0 of enum type Slot" */._Arr_0[:]

	// A composite literal that sets a field.
	e = Slot /* ERROR "cannot build enum type Slot with a composite literal" */ {_tag: 0, _Num_0: 1}
	e = Slot /* ERROR "cannot build enum type Slot with a composite literal" */ {_tag: 7}
	e = Slot /* ERROR "cannot build enum type Slot with a composite literal" */ {0, 1, [2]int{}, Cell{}, nil}

	// Allowed: reads, the empty literal, writes that do not reach the enum.
	_ = e._tag
	_ = e._Num_0
	_ = e._Arr_0[1]
	_ = &e
	e = Slot{}
	*p = Slot{}
	w.s = e
	s[0] = e
	e._Ptr_0.n = 1 // writes through the pointer, not the enum
	e._Ptr_0.Inc()
	_ = &e._Ptr_0.n
	_ = e._Box_0.n
	var c Cell
	c.n = 1
	c.Inc()
	_ = &c.n
}

// A conversion between an enum and a plain struct with the same fields, or
// between pointers to them, would build or write an enum value.
type slotRaw struct {
	_tag   uint8
	_Num_0 int
	_Arr_0 [2]int
	_Box_0 Cell
	_Ptr_0 *Cell
}

type Slot2 enum {
	Num(int)
	Arr([2]int)
	Box(Cell)
	Ptr(*Cell)
	Empty
}

// Slot3 has the same lowered fields as Slot, because Empty has no payload, but
// a different variant order and so a different go:enum tag. IdenticalIgnoreTags
// ignores that tag, so the conversion must be rejected by enumMismatch.
type Slot3 enum {
	Empty
	Num(int)
	Arr([2]int)
	Box(Cell)
	Ptr(*Cell)
}

// One and Two lower to the same struct{ _tag uint8 } but name different
// variants.
type One enum {
	Only
}

type Two enum {
	A
	B
}

func enumConversions(r slotRaw, e Slot, p *Slot, q *slotRaw) {
	_ = Slot(r /* ERROR "cannot convert between an enum type and a non-enum type" */)
	_ = slotRaw(e /* ERROR "cannot convert between an enum type and a non-enum type" */)
	_ = (*Slot)(q /* ERROR "cannot convert between an enum type and a non-enum type" */)
	_ = (*slotRaw)(p /* ERROR "cannot convert between an enum type and a non-enum type" */)

	// Allowed: between enum types with the same variants.
	_ = Slot2(e)
	_ = (*Slot2)(p)

	// Not allowed: the lowered fields match but the go:enum tag differs.
	_ = Slot3(e /* ERROR "cannot convert between enum types with different variants" */)
	_ = (*Slot3)(p /* ERROR "cannot convert between enum types with different variants" */)
}

func enumUnitConversions(a One, b Two) {
	_ = One(b /* ERROR "cannot convert between enum types with different variants" */)
	_ = Two(a /* ERROR "cannot convert between enum types with different variants" */)
}
