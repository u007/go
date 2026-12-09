// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !goexperiment.jsonv2

package json

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
)

// TestEnumExtrasNotBuffered checks that extra members are rejected by the
// count, not buffered into a map: the allocation count must not grow with the
// number of extras.
func TestEnumExtrasNotBuffered(t *testing.T) {
	hostile := func(extra int) []byte {
		var b strings.Builder
		b.WriteString(`{"Circle":2`)
		for i := 0; i < extra; i++ {
			fmt.Fprintf(&b, `,"x%d":%d`, i, i)
		}
		b.WriteString("}")
		return []byte(b.String())
	}
	small, large := hostile(10), hostile(1000)
	var e enumShape
	smallAllocs := testing.AllocsPerRun(10, func() {
		e = enumShape_Point()
		Unmarshal(small, &e)
	})
	largeAllocs := testing.AllocsPerRun(10, func() {
		e = enumShape_Point()
		Unmarshal(large, &e)
	})
	if largeAllocs-smallAllocs > 50 {
		t.Errorf("allocations grew with extra members: %.0f for 10 extras, %.0f for 1000", smallAllocs, largeAllocs)
	}
}

type enumDeep enum {
	Wrap(*enumDeep)
	End
}

// Decoding nested enums allocates in proportion to the depth, not its square.
func TestEnumNestedDecodeLinear(t *testing.T) {
	nested := func(n int) []byte {
		return []byte(strings.Repeat(`{"Wrap":`, n) + `"End"` + strings.Repeat(`}`, n))
	}
	bytesFor := func(n int) uint64 {
		in := nested(n)
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		var v enumDeep
		if err := Unmarshal(in, &v); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	small, large := bytesFor(500), bytesFor(4000)
	if large > 24*small {
		t.Errorf("allocated %d bytes at depth 500 and %d at depth 4000, want linear growth", small, large)
	}
}
