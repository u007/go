// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"./a"
	"fmt"
)

type Result[T any] enum {
	Ok(T)
	Err(string)
}

type Pair[K comparable, V any] enum {
	Both(K, V)
	Neither
}

type holder struct{ R Result[float64] }

func must(ok bool, what string) {
	if !ok {
		panic(what)
	}
}

func ret() Result[int] { return Result_Err("ret") }

func arg(r Result[string]) Result[string] { return r }

func two[T comparable](x T, r Result[T]) Result[T] { return r }

func variadic[T comparable](x T, rs ...Result[T]) []Result[T] { return rs }

func generic[T comparable]() Result[T] {
	var r Result[T] = Result_Err("generic")
	lit := func() Result[T] { return Result_Err("lit") }
	must(lit() == Result_Err[T]("lit"), "function literal return")
	return r
}

func main() {
	var v Result[int] = Result_Err("var")
	must(v == Result_Err[int]("var"), "var declaration")

	var w Result[bool]
	w = Result_Err("assign")
	must(w == Result_Err[bool]("assign"), "assignment")

	must(ret() == Result_Err[int]("ret"), "return")
	must(arg(Result_Err("arg")) == Result_Err[string]("arg"), "argument")
	must(generic[byte]() == Result_Err[byte]("generic"), "generic function")

	h := holder{R: Result_Err("field")}
	must(h.R == Result_Err[float64]("field"), "struct field")

	s := []Result[int]{Result_Err("elem")}
	must(s[0] == Result_Err[int]("elem"), "slice element")

	m := map[string]Pair[string, int]{"k": Pair_Neither()}
	must(m["k"] == Pair_Neither[string, int](), "map value, two type parameters")

	var x a.R[float64] = a.R_Err("pkg")
	must(x == a.R_Err[float64]("pkg"), "imported enum")

	must(v == Result_Err("var"), "comparison, constructor right")
	must(Result_Err("var") == v, "comparison, constructor left")
	must(Result_Err("other") != v, "comparison, not equal")
	must(x == a.R_Err("pkg"), "comparison, imported constructor")

	s[0] = Result_Err("index")
	must(s[0] == Result_Err[int]("index"), "assignment to slice element")
	h.R = Result_Err("selector")
	must(h.R == Result_Err[float64]("selector"), "assignment to field")
	p := &v
	*p = Result_Err("deref")
	must(v == Result_Err[int]("deref"), "assignment through pointer")
	m["k"] = Pair_Neither()
	must(m["k"] == Pair_Neither[string, int](), "assignment to map value")

	must(two(1, Result_Err("two")) == Result_Err[int]("two"), "generic argument")
	must(two(Result_Ok(true), Result_Err("ok")) == Result_Err[Result[bool]]("ok"), "generic argument, constructor inferring its own")
	must(len(variadic("s", Result_Err("a"), Result_Err("b"))) == 2, "generic variadic argument")

	fmt.Print("")
}
