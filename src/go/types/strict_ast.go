// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file contains the parts of the strict-mode checks that depend on the
// shape of the syntax tree. The rest of the checks (strict.go, strict_flow.go,
// strict_facts.go, strict_zero.go) is shared with go/types, which generates
// its copies from the types2 files; go/types has a counterpart of this file,
// strict_ast.go, with the same declarations. Keep them in step: a change to the
// behavior of one is a change to the behavior of the other.

package types

import (
	"go/ast"
	"go/token"
	. "internal/types/errors"
)

// inStrictFile reports whether pos lies in a file that was checked by check and
// carries a //go:strict directive. A position inside a //line-directed region
// is attributed to the file that contains it. Positions in files that check did
// not check (for example, in imported packages) report false.
func (check *Checker) inStrictFile(pos token.Pos) bool {
	if !pos.IsValid() {
		return false
	}
	f := check.fset.File(pos)
	return f != nil && check.strictFiles[f]
}

// posArg returns pos as an argument of an error message format.
func (check *Checker) posArg(pos token.Pos) any { return check.fset.Position(pos) }

// isEnumGenPanic reports whether name is a panic that the checker generated
// for an enum switch. go/types does not rewrite switches, so it has none.
func (check *Checker) isEnumGenPanic(name *ast.Ident) bool { return false }

// isAddrOf reports whether e, without parentheses, is an address operation &x.
func isAddrOf(e ast.Expr) bool {
	op, _ := ast.Unparen(e).(*ast.UnaryExpr)
	return op != nil && op.Op == token.AND
}

// addrOperand returns x if e, without parentheses, is the address operation
// &x, and nil otherwise.
func addrOperand(e ast.Expr) ast.Expr {
	if op, _ := ast.Unparen(e).(*ast.UnaryExpr); op != nil && op.Op == token.AND {
		return op.X
	}
	return nil
}

// starOperand returns x if e, without parentheses, is the indirection *x, and
// nil otherwise.
func starOperand(e ast.Expr) ast.Expr {
	if star, _ := ast.Unparen(e).(*ast.StarExpr); star != nil {
		return star.X
	}
	return nil
}

// instOperand returns the generic function of e if e is an instantiation
// f[T], and e otherwise.
func instOperand(e ast.Expr) ast.Expr {
	switch ix := e.(type) {
	case *ast.IndexExpr:
		return ast.Unparen(ix.X)
	case *ast.IndexListExpr:
		return ast.Unparen(ix.X)
	}
	return e
}

// binaryCond returns the kind of the binary expression cond, without
// parentheses, and its operands. The kind is condOther, and the operands are
// nil, if cond is another expression.
func binaryCond(cond ast.Expr) (op condOp, x, y ast.Expr) {
	b, _ := ast.Unparen(cond).(*ast.BinaryExpr)
	if b == nil {
		return condOther, nil, nil
	}
	switch b.Op {
	case token.LAND:
		return condAnd, b.X, b.Y
	case token.LOR:
		return condOr, b.X, b.Y
	case token.EQL:
		return condEql, b.X, b.Y
	case token.NEQ:
		return condNeq, b.X, b.Y
	}
	return condOther, nil, nil
}

// strictNamedResults reports each named result of zero-unsafe type of a
// function declaration or literal. A function type has no body, so its named
// results are never zero values. Blank results count as named. ftyp is the
// function's type, and results holds the corresponding variables, one per
// result: a field that declares several names declares several results.
func (check *Checker) strictNamedResults(ftyp *ast.FuncType, results *Tuple) {
	fields := ftyp.Results
	if fields == nil {
		return
	}
	i := 0
	for _, f := range fields.List {
		if len(f.Names) == 0 {
			i++ // an unnamed result
			continue
		}
		for _, name := range f.Names {
			if i >= results.Len() {
				return
			}
			v := results.At(i)
			i++
			if !check.inStrictFile(name.Pos()) || !check.isZeroUnsafe(v.typ) {
				continue
			}
			check.errorf(name, BadDecl, "strict: named result %s of zero-unsafe type %s is not allowed; declare the result unnamed", name.Name, v.typ)
		}
	}
}

// funcLit checks a function literal: its parameters and results are declared in
// a scope of their own, and its body is part of the enclosing function.
func (s *exclusionScan) funcLit(n *ast.FuncLit) {
	s.depth++
	s.open()
	if n.Type.Params != nil {
		for _, f := range n.Type.Params.List {
			for _, name := range f.Names {
				s.declare(name.Name, name.NamePos, 1)
			}
		}
	}
	if n.Type.Results != nil {
		for _, f := range n.Type.Results.List {
			for _, name := range f.Names {
				s.declare(name.Name, name.NamePos, 2)
			}
		}
	}
	if n.Body != nil {
		s.stmts(n.Body.List)
	}
	s.close()
	s.depth--
}

// visit is the callback of ast.Inspect. It handles the nodes that open a scope
// or declare names, and returns true for the others, whose children it then
// visits.
func (s *exclusionScan) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.Ident:
		s.use(n)
	case *ast.SelectorExpr:
		if name, ok := ast.Unparen(n.X).(*ast.Ident); ok {
			// A method with a pointer receiver takes the address of its operand.
			// The method is known only after checking, so any selector counts.
			for pos := s.lookup(name.Name); pos.IsValid(); pos = s.alias[pos] {
				s.sel[pos] = true
			}
		}
		s.expr(n.X) // Sel names a field or method, not a variable
		return false
	case *ast.BranchStmt:
		return false // a label
	case *ast.LabeledStmt:
		s.node(n.Stmt)
		return false
	case *ast.UnaryExpr:
		if n.Op == token.AND {
			if name, ok := ast.Unparen(n.X).(*ast.Ident); ok {
				for pos := s.lookup(name.Name); pos.IsValid(); pos = s.alias[pos] {
					s.ex[pos] = true
				}
			}
		}
	case *ast.FuncLit:
		s.funcLit(n)
		return false
	case *ast.BlockStmt:
		s.open()
		s.stmts(n.List)
		s.close()
		return false
	case *ast.IfStmt:
		s.open()
		s.node(n.Init)
		s.expr(n.Cond)
		s.node(n.Body)
		s.node(n.Else)
		s.close()
		return false
	case *ast.ForStmt:
		s.open()
		s.node(n.Init)
		s.expr(n.Cond)
		s.node(n.Post)
		s.node(n.Body)
		s.close()
		return false
	case *ast.RangeStmt:
		// The range expression is evaluated before the variables are declared.
		s.open()
		s.expr(n.X)
		for _, x := range []ast.Expr{n.Key, n.Value} {
			if name, ok := x.(*ast.Ident); ok && n.Tok == token.DEFINE {
				s.define(name, 2)
				s.use(name)
			} else {
				s.bind(x, 2)
				s.expr(x)
			}
		}
		s.node(n.Body)
		s.close()
		return false
	case *ast.AssignStmt:
		if n.Tok == token.DEFINE {
			// The right-hand side is evaluated before the names are declared.
			s.exprs(n.Rhs)
			for _, x := range n.Lhs {
				if name, ok := x.(*ast.Ident); ok {
					s.define(name, 1)
					s.use(name)
				}
			}
			return false
		}
		for _, x := range n.Lhs {
			s.bind(x, 1)
		}
		s.exprs(n.Lhs)
		s.exprs(n.Rhs)
		return false
	case *ast.IncDecStmt:
		s.bind(n.X, 1)
	case *ast.DeclStmt:
		if gd, ok := n.Decl.(*ast.GenDecl); ok {
			for _, spec := range gd.Specs {
				switch sp := spec.(type) {
				case *ast.ValueSpec:
					s.expr(sp.Type)
					s.exprs(sp.Values)
					for _, name := range sp.Names {
						if gd.Tok == token.VAR {
							s.declare(name.Name, name.NamePos, 1)
						} else {
							s.enter(name.Name, token.NoPos)
						}
					}
				case *ast.TypeSpec:
					s.enter(sp.Name.Name, token.NoPos)
					s.expr(sp.Type)
				}
			}
		}
		return false
	case *ast.SwitchStmt:
		s.open()
		s.node(n.Init)
		s.expr(n.Tag)
		for _, st := range n.Body.List {
			if cc, ok := st.(*ast.CaseClause); ok {
				s.open()
				s.exprs(cc.List)
				for _, e := range cc.List {
					if call, ok := e.(*ast.CallExpr); ok {
						for _, arg := range call.Args {
							if name, ok := arg.(*ast.Ident); ok {
								s.caseBinding(name)
							}
						}
					}
				}
				s.stmts(cc.Body)
				s.close()
			}
		}
		s.close()
		return false
	case *ast.TypeSwitchStmt:
		s.open()
		s.node(n.Init)
		// The guard names one variable, declared in every clause.
		var guard *ast.Ident
		if a, ok := n.Assign.(*ast.AssignStmt); ok {
			guard, _ = a.Lhs[0].(*ast.Ident)
			s.expr(a.Rhs[0])
		} else {
			s.node(n.Assign)
		}
		if guard != nil {
			s.bound[guard.NamePos]++
		}
		for _, st := range n.Body.List {
			if cc, ok := st.(*ast.CaseClause); ok {
				s.open()
				if guard != nil {
					s.enter(guard.Name, guard.NamePos)
				}
				s.exprs(cc.List)
				s.stmts(cc.Body)
				s.close()
			}
		}
		s.close()
		return false
	case *ast.SelectStmt:
		for _, st := range n.Body.List {
			if cc, ok := st.(*ast.CommClause); ok {
				s.open()
				s.node(cc.Comm)
				s.stmts(cc.Body)
				s.close()
			}
		}
		return false
	}
	return true
}

func (s *exclusionScan) exprs(list []ast.Expr) {
	for _, x := range list {
		s.expr(x)
	}
}

// flowCaseCond returns the condition that the case expression e of the
// expression switch s tests: e itself in a tagless switch, and tag == e otherwise.
func flowCaseCond(s *ast.SwitchStmt, e ast.Expr) ast.Expr {
	if s.Tag == nil {
		return e
	}
	return &ast.BinaryExpr{X: s.Tag, Op: token.EQL, Y: e}
}

// assignedNames returns the names that loop assigns anywhere, in its header or
// body. A narrowing of such a name does not survive the loop, because the body
// may run and assign it, and the state after the loop is the state on entry.
func assignedNames(loop ast.Node) map[string]bool {
	names := make(map[string]bool)
	add := func(lhs ...ast.Expr) {
		for _, x := range lhs {
			if name, ok := ast.Unparen(x).(*ast.Ident); ok {
				names[name.Name] = true
			}
		}
	}
	ast.Inspect(loop, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			add(n.Lhs...)
		case *ast.IncDecStmt:
			add(n.X)
		case *ast.RangeStmt:
			if n.Tok != token.DEFINE {
				add(n.Key, n.Value)
			}
		}
		return true
	})
	return names
}

// stmt scans the top-level statement st of a function body, as a step of
// paramFacts. It reports whether the statement is simple, so that the scan
// continues after it.
func (s *paramScan) stmt(st ast.Stmt) (simple bool) {
	simple = true
	switch st := st.(type) {
	case *ast.DeferStmt:
		// A deferred call runs at the end: it decides by no use, but
		// it does not end the scan.
		s.visit(st, false)
	case *ast.ExprStmt, *ast.AssignStmt, *ast.IncDecStmt, *ast.SendStmt, *ast.DeclStmt, *ast.EmptyStmt:
		s.visit(st, true)
	case *ast.IfStmt:
		s.visit(st.Init, true)
		s.visit(st.Cond, true)
		s.visit(st.Body, false)
		s.visit(st.Else, false)
		simple = !leaves(st)
	case *ast.SwitchStmt:
		s.visit(st.Init, true)
		s.visit(st.Tag, true)
		s.visit(st.Body, false)
		simple = !leaves(st)
	case *ast.ForStmt:
		s.visit(st.Init, true)
		s.visit(st.Cond, true)
		s.visit(st.Post, false)
		s.visit(st.Body, false)
		simple = !leaves(st)
	case *ast.RangeStmt:
		s.visit(st.X, true)
		s.visit(st.Key, false)
		s.visit(st.Value, false)
		s.visit(st.Body, false)
		simple = !leaves(st)
	case *ast.ReturnStmt:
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
func (s *paramScan) visit(n ast.Node, sure bool) {
	if n == nil {
		return
	}
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			if i, ok := s.names[n.Name]; ok {
				s.mention |= 1 << i
				if d, ok := s.b.derefs[n]; ok && sure {
					s.found = append(s.found, d)
				}
			}
		case *ast.FuncLit:
			s.escapes(n.Body)
			return false
		case *ast.BinaryExpr:
			if n.Op == token.LAND || n.Op == token.LOR {
				s.visit(n.X, sure)
				s.visit(n.Y, false)
				return false
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				// Only &p takes the address of p; &p.f and &T{p.f} use it.
				if _, ok := ast.Unparen(n.X).(*ast.Ident); ok {
					s.escapes(n.X)
					return false
				}
			}
		}
		return true
	})
}
