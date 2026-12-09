// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file is not strict, and sorts before the strict file: its bodies are
// checked first, before the functions that they call.

package samepkg

import "io"

// Early returns the result of a function declared in a later file.
func Early() io.Reader { return Later() }

func Later() io.Reader { return Impl{} }
