// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file contains the parts of the strict-mode checks that depend on the
// shape of the syntax tree. The rest of the checks (strict.go, strict_flow.go,
// strict_facts.go, strict_zero.go) is shared with go/types, which generates
// its copies from the types2 files; go/types has a counterpart of this file,
// strict_ast.go, with the same declarations. Keep them in step: a change to the
// behavior of one is a change to the behavior of the other.

package types2

import (
	"cmd/compile/internal/syntax"
	. "internal/types/errors"
)

// inStrictFile reports whether pos lies in a file that was checked by check and
// carries a //go:strict directive. A position inside a //line-directed region
// is attributed to the file that contains it. Positions in files that check did
// not check (for example, in imported packages) report false.
func (check *Checker) inStrictFile(pos syntax.Pos) bool {
	return check.strictFiles[pos.FileBase()]
}

// posArg returns pos as an argument of an error message format.
func (check *Checker) posArg(pos syntax.Pos) any { return pos }

// isEnumGenPanic reports whether name is a panic that the checker generated
// for an enum switch. go/types does not rewrite switches, so it has none.
func (check *Checker) isEnumGenPanic(name *syntax.Name) bool { return check.enumGen[name] }

// isAddrOf reports whether e, without parentheses, is an address operation &x.
func isAddrOf(e syntax.Expr) bool {
	op, _ := syntax.Unparen(e).(*syntax.Operation)
	return op != nil && op.Op == syntax.And && op.Y == nil
}

// addrOperand returns x if e, without parentheses, is the address operation
// &x, and nil otherwise.
func addrOperand(e syntax.Expr) syntax.Expr {
	if op, _ := syntax.Unparen(e).(*syntax.Operation); op != nil && op.Op == syntax.And && op.Y == nil {
		return op.X
	}
	return nil
}

// starOperand returns x if e, without parentheses, is the indirection *x, and
// nil otherwise.
func starOperand(e syntax.Expr) syntax.Expr {
	if op, _ := syntax.Unparen(e).(*syntax.Operation); op != nil && op.Op == syntax.Mul && op.Y == nil {
		return op.X
	}
	return nil
}

// instOperand returns the generic function of e if e is an instantiation
// f[T], and e otherwise.
func instOperand(e syntax.Expr) syntax.Expr {
	if ix, _ := e.(*syntax.IndexExpr); ix != nil {
		return syntax.Unparen(ix.X)
	}
	return e
}

// binaryCond returns the kind of the binary expression cond, without
// parentheses, and its operands. The kind is condOther, and the operands are
// nil, if cond is another expression.
func binaryCond(cond syntax.Expr) (op condOp, x, y syntax.Expr) {
	b, _ := syntax.Unparen(cond).(*syntax.Operation)
	if b == nil || b.Y == nil {
		return condOther, nil, nil
	}
	switch b.Op {
	case syntax.AndAnd:
		return condAnd, b.X, b.Y
	case syntax.OrOr:
		return condOr, b.X, b.Y
	case syntax.Eql:
		return condEql, b.X, b.Y
	case syntax.Neq:
		return condNeq, b.X, b.Y
	}
	return condOther, nil, nil
}

// strictNamedResults reports each named result of zero-unsafe type of a
// function declaration or literal. A function type has no body, so its named
// results are never zero values. Blank results count as named. ftyp is the
// function's type, and results holds the corresponding variables, one per
// result.
func (check *Checker) strictNamedResults(ftyp *syntax.FuncType, results *Tuple) {
	for i, f := range ftyp.ResultList {
		if f.Name == nil || i >= results.Len() || !check.inStrictFile(f.Name.Pos()) || !check.isZeroUnsafe(results.At(i).typ) {
			continue
		}
		check.errorf(f.Name, BadDecl, "strict: named result %s of zero-unsafe type %s is not allowed; declare the result unnamed", f.Name.Value, results.At(i).typ)
	}
}

// strictSliceExpr records the slice expression e, which reslices a slice of
// type s, in check.LenBounded if its high bound could expose zero values of a
// zero-unsafe element type: append leaves such values between the length and
// the capacity of a slice. The compiler then bounds e by the length at run
// time. This check has no go/types counterpart.
func (check *Checker) strictSliceExpr(e *syntax.SliceExpr, s *Slice) {
	if check.LenBounded != nil && e.Index[1] != nil && check.inStrictFile(e.Pos()) && check.isZeroUnsafe(s.elem) {
		check.LenBounded[e] = true
	}
}

// funcLit checks a function literal: its parameters and results are declared in
// a scope of their own, and its body is part of the enclosing function.
func (s *exclusionScan) funcLit(n *syntax.FuncLit) {
	s.depth++
	s.open()
	for _, f := range n.Type.ParamList {
		if f.Name != nil {
			s.declare(f.Name.Value, f.Name.Pos(), 1)
		}
	}
	for _, f := range n.Type.ResultList {
		if f.Name != nil {
			s.declare(f.Name.Value, f.Name.Pos(), 2)
		}
	}
	if n.Body != nil {
		s.stmts(n.Body.List)
	}
	s.close()
	s.depth--
}

// visit is the callback of syntax.Inspect. It handles the nodes that open a
// scope or declare names, and returns true for the others, whose children it
// then visits.
func (s *exclusionScan) visit(n syntax.Node) bool {
	switch n := n.(type) {
	case *syntax.Name:
		s.use(n)
	case *syntax.SelectorExpr:
		if name, ok := syntax.Unparen(n.X).(*syntax.Name); ok {
			// A method with a pointer receiver takes the address of its operand.
			// The method is known only after checking, so any selector counts.
			for pos := s.lookup(name.Value); pos.IsKnown(); pos = s.alias[pos] {
				s.sel[pos] = true
			}
		}
		s.expr(n.X) // Sel names a field or method, not a variable
		return false
	case *syntax.BranchStmt:
		return false // a label
	case *syntax.LabeledStmt:
		s.node(n.Stmt)
		return false
	case *syntax.Operation:
		if n.Op == syntax.And && n.Y == nil {
			if name, ok := syntax.Unparen(n.X).(*syntax.Name); ok {
				for pos := s.lookup(name.Value); pos.IsKnown(); pos = s.alias[pos] {
					s.ex[pos] = true
				}
			}
		}
	case *syntax.FuncLit:
		s.funcLit(n)
		return false
	case *syntax.BlockStmt:
		s.open()
		s.stmts(n.List)
		s.close()
		return false
	case *syntax.IfStmt:
		s.open()
		s.node(n.Init)
		s.expr(n.Cond)
		s.node(n.Then)
		s.node(n.Else)
		s.close()
		return false
	case *syntax.ForStmt:
		s.open()
		s.node(n.Init)
		s.expr(n.Cond)
		s.node(n.Post)
		s.node(n.Body)
		s.close()
		return false
	case *syntax.RangeClause:
		// The range expression is evaluated before the variables are declared.
		s.expr(n.X)
		for _, x := range syntax.UnpackListExpr(n.Lhs) {
			if name, ok := x.(*syntax.Name); ok && n.Def {
				s.define(name, 2)
				s.use(name)
			} else {
				s.bind(x, 2)
				s.expr(x)
			}
		}
		return false
	case *syntax.AssignStmt:
		if n.Op == syntax.Def {
			// The right-hand side is evaluated before the names are declared.
			s.expr(n.Rhs)
			for _, x := range syntax.UnpackListExpr(n.Lhs) {
				if name, ok := x.(*syntax.Name); ok {
					s.define(name, 1)
					s.use(name)
				}
			}
			return false
		}
		for _, x := range syntax.UnpackListExpr(n.Lhs) {
			s.bind(x, 1)
		}
		s.expr(n.Lhs)
		s.expr(n.Rhs) // nil for x++ and x--
		return false
	case *syntax.DeclStmt:
		for _, d := range n.DeclList {
			switch d := d.(type) {
			case *syntax.VarDecl:
				s.expr(d.Type)
				s.expr(d.Values)
				for _, name := range d.NameList {
					s.declare(name.Value, name.Pos(), 1)
				}
			case *syntax.ConstDecl:
				s.expr(d.Type)
				s.expr(d.Values)
				for _, name := range d.NameList {
					s.enter(name.Value, syntax.Pos{})
				}
			case *syntax.TypeDecl:
				s.enter(d.Name.Value, syntax.Pos{})
				s.expr(d.Type)
			}
		}
		return false
	case *syntax.SwitchStmt:
		s.open()
		s.node(n.Init)
		guard, _ := n.Tag.(*syntax.TypeSwitchGuard)
		if guard != nil {
			s.expr(guard.X)
			if guard.Lhs != nil {
				s.bound[guard.Lhs.Pos()]++ // one variable, declared in every clause
			}
		} else {
			s.expr(n.Tag)
		}
		for _, c := range n.Body {
			s.open()
			if guard != nil && guard.Lhs != nil {
				s.enter(guard.Lhs.Value, guard.Lhs.Pos())
			}
			s.expr(c.Cases)
			for _, e := range syntax.UnpackListExpr(c.Cases) {
				if call, ok := e.(*syntax.CallExpr); ok {
					for _, arg := range call.ArgList {
						if name, ok := arg.(*syntax.Name); ok {
							s.caseBinding(name)
						}
					}
				}
			}
			s.stmts(c.Body)
			s.close()
		}
		s.close()
		return false
	case *syntax.SelectStmt:
		for _, c := range n.Body {
			s.open()
			s.node(c.Comm)
			s.stmts(c.Body)
			s.close()
		}
		return false
	}
	return true
}

// flowCaseCond returns the condition that the case expression e of the
// expression switch s tests: e itself in a tagless switch, and tag == e otherwise.
func flowCaseCond(s *syntax.SwitchStmt, e syntax.Expr) syntax.Expr {
	if s.Tag == nil {
		return e
	}
	return &syntax.Operation{Op: syntax.Eql, X: s.Tag, Y: e}
}

// assignedNames returns the names that loop assigns anywhere, in its header or
// body. A narrowing of such a name does not survive the loop, because the body
// may run and assign it, and the state after the loop is the state on entry.
func assignedNames(loop syntax.Node) map[string]bool {
	names := make(map[string]bool)
	add := func(lhs syntax.Expr) {
		for _, x := range syntax.UnpackListExpr(lhs) {
			if name, ok := syntax.Unparen(x).(*syntax.Name); ok {
				names[name.Value] = true
			}
		}
	}
	syntax.Inspect(loop, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.AssignStmt:
			add(n.Lhs)
		case *syntax.RangeClause:
			if !n.Def {
				add(n.Lhs)
			}
		}
		return true
	})
	return names
}

// stmt scans the top-level statement st of a function body, as a step of
// paramFacts. It reports whether the statement is simple, so that the scan
// continues after it.
func (s *paramScan) stmt(st syntax.Stmt) (simple bool) {
	simple = true
	switch st := st.(type) {
	case *syntax.ExprStmt, *syntax.AssignStmt, *syntax.SendStmt, *syntax.DeclStmt, *syntax.EmptyStmt:
		s.visit(st, true)
	case *syntax.CallStmt:
		// A deferred call runs at the end, and a go statement's call in
		// another goroutine: neither decides by a use.
		s.visit(st, false)
	case *syntax.IfStmt:
		s.visit(st.Init, true)
		s.visit(st.Cond, true)
		s.visit(st.Then, false)
		s.visit(st.Else, false)
		simple = !leaves(st)
	case *syntax.SwitchStmt:
		s.visit(st.Init, true)
		s.visit(st.Tag, true)
		for _, c := range st.Body {
			s.visit(c, false)
		}
		simple = !leaves(st)
	case *syntax.ForStmt:
		s.visit(st.Init, true)
		s.visit(st.Cond, true)
		s.visit(st.Post, false)
		s.visit(st.Body, false)
		simple = !leaves(st)
	case *syntax.ReturnStmt:
		s.visit(st, true)
		simple = !leaves(st)
	default:
		s.visit(st, false)
		simple = !leaves(st)
	}
	return simple
}

// visit scans n, a part of the current statement. If sure is set, the part is
// surely evaluated, but for the right operand of && and || and the bodies of
// function literals.
func (s *paramScan) visit(n syntax.Node, sure bool) {
	if n == nil {
		return
	}
	syntax.Inspect(n, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Name:
			if i, ok := s.names[n.Value]; ok {
				s.mention |= 1 << i
				if d, ok := s.b.derefs[n]; ok && sure {
					s.found = append(s.found, d)
				}
			}
		case *syntax.FuncLit:
			s.escapes(n.Body)
			return false
		case *syntax.Operation:
			switch {
			case n.Op == syntax.AndAnd || n.Op == syntax.OrOr:
				s.visit(n.X, sure)
				s.visit(n.Y, false)
				return false
			case n.Op == syntax.And && n.Y == nil:
				// Only &p takes the address of p; &p.f and &T{p.f} use it.
				if _, ok := syntax.Unparen(n.X).(*syntax.Name); ok {
					s.escapes(n.X)
					return false
				}
			}
		}
		return true
	})
}
