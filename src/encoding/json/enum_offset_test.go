// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !goexperiment.jsonv2

package json

import (
	"strings"
	"testing"
)

// An UnmarshalTypeError points at the offending value, not at an equal
// earlier key or past the end of a skipped value.
func TestEnumErrorOffsets(t *testing.T) {
	var s struct {
		A enumShape `json:",adjacent"`
	}
	in := `{"A":{"tag":"Circle","value":"Circle"}}`
	err := Unmarshal([]byte(in), &s)
	te, ok := err.(*UnmarshalTypeError)
	if !ok || te.Offset != int64(strings.LastIndex(in, `"Circle"`)+len(`"Circle"`)) {
		t.Errorf("payload error = %#v, want offset at the end of the payload %q", err, `"Circle"`)
	}

	var e enumShape
	err = Unmarshal([]byte(`[1,2]`), &e)
	te, ok = err.(*UnmarshalTypeError)
	if !ok || te.Offset != 0 {
		t.Errorf("array error = %#v, want offset 0", err)
	}
}
