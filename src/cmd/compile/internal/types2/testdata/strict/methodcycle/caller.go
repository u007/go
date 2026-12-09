//go:strict

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// The methods that a strict body may call are found by the name of the
// selector, and a cycle through methods with several names is completed.

package methodcycle

func use(c Cy) {
	c.MA(1).Read(nil)
	c.MB(1).Read(nil)
}
