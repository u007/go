// run

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test that package fmt prints enum values as Variant or Variant(payload, ...)
// for %v and %+v, and leaves %#v alone.

package main

import (
	"fmt"
	"strings"
)

type Shape enum {
	Circle(float64)
	Rect(float64, float64)
	Point
}

type Wrap enum {
	Box(Shape)
	Empty
}

type Pair[T any] enum {
	Two(T, T)
	Zero
}

type Named enum {
	A(int)
	B
}

func (n Named) String() string { return "named!" }

type Holder struct {
	S  Shape
	O  Option[int]
	Xs []Shape
}

var failed bool

func check(got, want string) {
	if got != want {
		failed = true
		fmt.Printf("got %q, want %q\n", got, want)
	}
}

func main() {
	check(fmt.Sprint(Shape_Point()), "Point")
	check(fmt.Sprint(Shape_Circle(2)), "Circle(2)")
	check(fmt.Sprintf("%v", Shape_Rect(2, 3)), "Rect(2, 3)")
	check(fmt.Sprintf("%+v", Shape_Rect(2, 3)), "Rect(2, 3)")
	check(fmt.Sprint(Wrap_Box(Shape_Circle(1.5))), "Box(Circle(1.5))")
	check(fmt.Sprint(Wrap_Empty()), "Empty")
	check(fmt.Sprint(Pair_Two[int](1, 2)), "Two(1, 2)")
	check(fmt.Sprint(Pair_Zero[string]()), "Zero")
	check(fmt.Sprint(Some(5)), "Some(5)")
	check(fmt.Sprint(Option[int]{}), "None")
	var none Option[string] = None
	check(fmt.Sprintf("%+v", none), "None")
	check(fmt.Sprint(Some("x")), "Some(x)")
	check(fmt.Sprintf("%v", Some(Some(3))), "Some(Some(3))")

	h := Holder{Shape_Point(), Some(1), []Shape{Shape_Circle(1), Shape_Rect(1, 2)}}
	check(fmt.Sprint(h), "{Point Some(1) [Circle(1) Rect(1, 2)]}")
	check(fmt.Sprintf("%+v", h), "{S:Point O:Some(1) Xs:[Circle(1) Rect(1, 2)]}")

	s := Shape_Circle(2)
	check(fmt.Sprint(&s), "&Circle(2)")
	check(fmt.Sprint([]*Shape{&s}[0]), "&Circle(2)")

	// A String method wins.
	check(fmt.Sprint(Named_A(1)), "named!")
	check(fmt.Sprint(Named_B()), "named!")
	check(fmt.Sprint(Wrap_Box(Shape_Point())), "Box(Point)")

	// Other verbs are unchanged: the payload is printed with the verb.
	check(fmt.Sprintf("%d", Shape_Circle(2)), "{0 %!d(float64=2) %!d(float64=0) %!d(float64=0)}")

	// %#v keeps the struct form.
	g := fmt.Sprintf("%#v", Shape_Circle(2))
	if strings.HasPrefix(g, "Circle(") || !strings.Contains(g, "_tag") {
		failed = true
		fmt.Printf("%%#v changed: %s\n", g)
	}
	g = fmt.Sprintf("%#v", Some(5))
	if strings.HasPrefix(g, "Some(") || !strings.Contains(g, "_tag") {
		failed = true
		fmt.Printf("%%#v changed: %s\n", g)
	}

	if failed {
		panic("enumfmt failed")
	}
}
