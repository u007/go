// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file implements the rule that source cannot write the fields of an
// enum type.
//
// An enum lowers to a struct with a tag field and one field per payload
// element. Code in the declaring package can name these fields. A write to
// the tag or to a payload would leave a value that no constructor can build:
// an unknown tag makes an exhaustive enum switch panic, and a payload of an
// inactive variant makes == report a difference. So an assignment to such a
// field, or to anything stored in it, an operation that takes its address, and
// a slice of an array payload (which aliases it) is an error. Reads stay
// allowed. A composite literal that sets fields builds a value as freely as a
// write, so it is allowed only in the constructors that the compiler generates;
// the empty literal is the zero value and stays allowed. For the same reason a
// conversion between an enum and a plain struct with the same fields, or
// between pointers to them, is an error.

package types2

import (
	"cmd/compile/internal/syntax"
	. "internal/types/errors"
)

// An enumRef describes a field of an enum type: the field, and the enum that
// declares it.
type enumRef struct {
	field string
	enum  Type
}

// noteEnumField records that the selector or index expression e, whose
// operand has type T, denotes a field of an enum type (or storage inside one).
// index is the field path of e if e is a field selector, and nil otherwise.
// indirect reports whether the path has a pointer indirection and addressable
// whether the operand is a variable: only then does e name storage inside the
// operand, and so inside the enum of the operand.
func (check *Checker) noteEnumField(e, x syntax.Expr, T Type, index []int, f *Var, indirect, addressable bool) {
	var owner Type // the type that declares f
	var s *Struct
	for _, i := range index {
		if p, _ := T.Underlying().(*Pointer); p != nil {
			T = p.base
		}
		owner = T
		s, _ = T.Underlying().(*Struct)
		if s == nil || i >= len(s.fields) {
			return
		}
		T = s.fields[i].typ
	}
	ref := check.enumFields[syntax.Unparen(x)]
	if s != nil && s.enumInfo != nil {
		ref = &enumRef{f.name, owner}
	} else if ref == nil || indirect || !addressable {
		return
	}
	if check.enumFields == nil {
		check.enumFields = make(map[syntax.Expr]*enumRef)
	}
	check.enumFields[e] = ref
}

// enumWrite reports an error and returns true if e, the target of an
// assignment, the operand of &, or the operand of a slice, is a field of an
// enum type or storage inside one. what is the verb ("assign to", "take
// address of", "slice"), and code the error code.
func (check *Checker) enumWrite(e syntax.Expr, what string, code Code) bool {
	e = syntax.Unparen(e) // report at the same position in both checkers
	if ref := check.enumFields[e]; ref != nil {
		check.errorf(e, code, "cannot %s field %s of enum type %s", what, ref.field, ref.enum)
		return true
	}
	return false
}

// enumLit reports an error and returns true if e, a composite literal of type
// base whose underlying struct is s, builds an enum value with n elements
// outside the generated constructors of that enum. A constructor is
// recognized as the package-level function named Type_Variant: the compiler
// declares that name, so source cannot declare it again.
func (check *Checker) enumLit(e syntax.Expr, base Type, s *Struct, n int) bool {
	if s.enumInfo == nil || n == 0 {
		return false
	}
	if t := asNamed(base); t != nil && check.decl != nil {
		obj := t.Origin().obj
		for _, v := range s.enumInfo.Variants {
			if obj.pkg == check.pkg && check.objMap[check.pkg.scope.Lookup(obj.name+"_"+v.Name)] == check.decl {
				return false
			}
		}
	}
	check.errorf(e, InvalidLit, "cannot build enum type %s with a composite literal; use its constructors", base)
	return true
}

// enumMismatch reports whether Vu and Tu cannot be converted, and then sets
// *cause if cause is not nil. It is called after IdenticalIgnoreTags(Vu, Tu)
// has succeeded, so the lowered fields match and only the go:enum struct tag,
// which names and orders the variants, can differ. Without this check a plain
// struct with the lowered fields would convert to an enum, a pointer to an
// enum to a pointer to it, and one enum to another whose variants are named or
// ordered differently, which could set a tag that the target type has no
// variant for.
func enumMismatch(Vu, Tu Type, cause *string) bool {
	vu, tu := enumInfoOf(Vu), enumInfoOf(Tu)
	if vu != nil && tu != nil {
		if sameEnumVariants(vu, tu) {
			return false
		}
		if cause != nil {
			*cause = "cannot convert between enum types with different variants"
		}
		return true
	}
	if vu != nil || tu != nil {
		if cause != nil {
			*cause = "cannot convert between an enum type and a non-enum type"
		}
		return true
	}
	return false
}

// sameEnumVariants reports whether a and b name the same variants in the same
// order with the same payload counts. The lowered fields already matched, so
// this also implies that the payload types match.
func sameEnumVariants(a, b *EnumInfo) bool {
	if len(a.Variants) != len(b.Variants) {
		return false
	}
	for i, v := range a.Variants {
		w := b.Variants[i]
		if v.Tag != w.Tag || v.Name != w.Name || len(v.PayloadTypes) != len(w.PayloadTypes) {
			return false
		}
	}
	return true
}

// enumCtor returns the result type of fn if fn, of signature sig, is the
// generated constructor Type_Variant of a generic enum type, else nil. The
// constructor of Type[P1, ..., Pn] has the type parameters P1, ..., Pn and
// returns Type[P1, ..., Pn].
func enumCtor(fn *Func, sig *Signature) *Named {
	if fn == nil || sig.TypeParams().Len() == 0 || sig.results.Len() != 1 {
		return nil
	}
	res := asNamed(sig.results.vars[0].typ)
	if res == nil {
		return nil
	}
	info := enumInfoOf(res)
	obj := res.Origin().obj
	if info == nil || fn.pkg != obj.pkg || fn.parent != obj.pkg.scope || res.TypeArgs().Len() != sig.TypeParams().Len() {
		return nil
	}
	for i, t := range res.TypeArgs().list() {
		if t != sig.TypeParams().At(i) {
			return nil
		}
	}
	for _, v := range info.Variants {
		if fn.name == obj.name+"_"+v.Name {
			return res
		}
	}
	return nil
}

// enumCtorNeedsTarget reports whether fn is the constructor of a generic enum
// type (see enumCtor) and some of its type parameters are not in its
// parameter types, so its arguments cannot infer them: Result_Err(string) of
// Result[T]. A call of fn without type arguments takes them from its target.
func enumCtorNeedsTarget(fn *Func) bool {
	sig, _ := fn.typ.(*Signature)
	if sig == nil || enumCtor(fn, sig) == nil {
		return false
	}
	for _, tp := range sig.TypeParams().list() {
		if !isParameterized([]*TypeParam{tp}, sig.params) {
			return true
		}
	}
	return false
}

// enumCtorTargs fills the missing type arguments in targs of a call of fn, the
// constructor of a generic enum type (see enumCtor), from T, the type the call
// result is assigned to: if T is an instance of the enum type, its type
// arguments are the constructor's. Arguments that disagree are reported by the
// inference that follows.
func (check *Checker) enumCtorTargs(fn *Func, sig *Signature, targs []Type, T *target) {
	if T == nil || T.foreign {
		return
	}
	res, want := enumCtor(fn, sig), asNamed(T.typ)
	if res == nil || want == nil || res.Origin() != want.Origin() {
		return
	}
	for i := range targs {
		if targs[i] == nil {
			targs[i] = want.TypeArgs().At(i)
		}
	}
}
