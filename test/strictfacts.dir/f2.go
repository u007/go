//go:strict

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package f

// Ring is declared in a strict file, so its elements are not nil. Its methods
// are declared in f.go, which is not strict.
type Ring []*T
