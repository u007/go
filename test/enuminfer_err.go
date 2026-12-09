// errorcheck

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Test where a generic enum constructor cannot take its type arguments from
// the target.

package p

type Result[T any] enum {
	Ok(T)
	Err(string)
}

func generic[T any](r Result[T]) {}

func two[T any](a, b Result[T]) {}

func f(v Result[int]) {
	r := Result_Err("no target")              // ERROR "cannot infer T"
	var x any = Result_Err("not an enum")     // ERROR "cannot infer T"
	generic(Result_Err("generic parameter"))  // ERROR "cannot infer T"
	_ = Result_Err("x") == Result_Err("both") // ERROR "cannot infer T"
	_ = Result_Err("blank")                   // ERROR "cannot infer T"
	generic(Result_Err(undefined))            // ERROR "undefined"
	two(Result_Err("x"), Result_Err("only"))  // ERROR "cannot infer T"
	var y Result[int] = Result_Ok("s")        // ERROR "cannot use"
	_, _, _ = r, x, y
}
