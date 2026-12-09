// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// This file is not strict, and sorts after the strict file.

package methodcycle

import "io"

type Impl struct{}

func (Impl) Read([]byte) (int, error) { return 0, nil }

// MA and MB call each other, and never return nil.
type Cy struct{}

func (c Cy) MA(n int) io.Reader {
	if n > 0 {
		return c.MB(n)
	}
	return Impl{}
}

func (c Cy) MB(n int) io.Reader { return c.MA(n - 1) }
