//go:strict

// Copyright 2026 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// What is checked at a use that needs a value, beyond the nil check of a local
// variable (use.go): method calls on interfaces, and expressions that are not
// local variables.

package strict

import (
	"io"
	"net/http"
	"os"
)

type embedsReader struct{ io.Reader }

// A strict interface type has no nil value, so its embedding is not checked.
type strictReader interface{ Read(p []byte) (int, error) }

type embedsStrict struct{ strictReader }

type holdsReader struct{ r io.Reader }

func getReader() io.Reader { return nil }

// A method call on a nullable interface local or parameter is an error, as is
// a method value.
func ifaceLocal(r io.Reader) {
	q := getReader()
	q /* ERROR "strict: q may be nil here; check q != nil first" */ .Read(nil)
	_ = q /* ERROR "strict: q may be nil here" */ .Read
	r /* ERROR "strict: r may be nil here" */ .Read(nil)
	if q != nil {
		q.Read(nil)
	}
}

// An interface field or call result is not tracked: a warning, once.
func ifaceUntracked(h holdsReader, p *holdsReader) {
	h /* ERROR "strict: warning: h.r (variable of interface type io.Reader) may be nil" */ .r.Read(nil)
	p /* ERROR "strict: warning: p.r (variable of interface type io.Reader) may be nil" */ .r.Read(nil)
	getReader /* ERROR "strict: warning: getReader() (value of interface type io.Reader) may be nil" */ ().Read(nil)
}

// A method promoted from an embedded nullable interface panics if the field is
// nil: a warning.
func ifaceEmbedded(e embedsReader, p *embedsReader, s embedsStrict) {
	e /* ERROR "strict: warning: e.Read may panic: the embedded field of type io.Reader may be nil" */ .Read(nil)
	p /* ERROR "strict: warning: p.Read may panic" */ .Read(nil)
	_ = e /* ERROR "strict: warning: e.Read may panic" */ .Read
	s.Read(nil)
}

// A method found through a type parameter's constraint is not checked: the
// type argument may be a nullable interface, and no value of type T is tracked.
func ifaceTypeParam[T io.Reader](t T) {
	t.Read(nil)
}

// A field, call result, or package variable of nullable type: one warning per
// use, also where the operand is evaluated twice.
func untracked(req http.Request, rp *http.Request) {
	_ = req /* ERROR "strict: warning: req.URL (variable of type *url.URL) may be nil" */ .URL.Path
	req /* ERROR "strict: warning: req.URL (variable of type *url.URL) may be nil" */ .URL.Path = "x"
	req /* ERROR "strict: warning: req.URL (variable of type *url.URL) may be nil" */ .URL.Path += "x"
	_ = *req /* ERROR "strict: warning: req.URL (variable of type *url.URL) may be nil" */ .URL
	_ = &req /* ERROR "strict: warning: req.URL (variable of type *url.URL) may be nil" */ .URL.Path
	req /* ERROR "strict: warning: req.Body (variable of interface type io.ReadCloser) may be nil" */ .Body.Close()
	req /* ERROR "strict: warning: req.GetBody (variable of type func() (io.ReadCloser, error)) may be nil" */ .GetBody()
	defer req /* ERROR "strict: warning: req.Body (variable of interface type io.ReadCloser) may be nil" */ .Body.Close()
	go req /* ERROR "strict: warning: req.GetBody (variable of type func() (io.ReadCloser, error)) may be nil" */ .GetBody()
	_ = rp /* ERROR "strict: warning: rp.URL (variable of type *url.URL) may be nil" */ .URL.Path
	for range req /* ERROR "strict: warning: req.TLS (variable of type *tls.ConnectionState) may be nil" */ .TLS.PeerCertificates {
	}
	_ = os /* ERROR "strict: warning: os.Stdout (variable of type *os.File) may be nil" */ .Stdout.Name()
	_ = http /* ERROR "strict: warning: http.DefaultClient (variable of type *http.Client) may be nil" */ .DefaultClient.Timeout
	http.DefaultClient = nil // a store is not a use
}

// A narrowed local copy needs no warning.
func untrackedChecked(req http.Request) {
	if u := req.URL; u != nil {
		u.Path = "x"
		u.Path += "x"
	}
}

// A function that contains goto tracks nothing, so a nullable value cannot be
// proven there: every use that needs a value is a warning, never silently
// accepted. A strict value needs none.
func gotoUse(name string, s *os.File) {
	f, _ := os.Open(name)
	if f == nil {
		goto done
	}
	f /* ERROR "strict: warning: f (variable of type *os.File) may be nil" */ .Close()
done:
	f /* ERROR "strict: warning: f (variable of type *os.File) may be nil" */ .Close()
	s.Close()
	r := getReader()
	r /* ERROR "strict: warning: r (variable of interface type io.Reader) may be nil" */ .Read(nil)
}

// A label is the target of a goto, so the statements after it are reachable
// even when the goto is the only route to them: they are still checked.
func gotoOnly() {
	f, _ := os.Open("x")
	goto done
done:
	f /* ERROR "strict: warning: f (variable of type *os.File) may be nil" */ .Close()
}

// Without goto, a label is not a jump target for statements: the loop after a
// return stays unreachable, so the use inside it is not checked. (The label is
// used by the break, so this is valid Go.)
func labelAfterReturn(r io.Reader) {
	return
loop:
	for {
		r.Read(nil)
		break loop
	}
}

// noFlow is the state of one function body: a goto in the enclosing function
// does not make a label in a function literal reachable, because a goto cannot
// cross a function boundary.
func literalLabel(r io.Reader) {
	_ = func() {
		return
	loop:
		for {
			r.Read(nil)
			break loop
		}
	}
	goto done
done:
	r /* ERROR "strict: warning: r (variable of interface type io.Reader) may be nil" */ .Read(nil)
}

// The same local compound assignment is one error.
func compound(req http.Request) {
	u := req.URL
	u /* ERROR "strict: u may be nil here" */ .Path += "x"
	u /* ERROR "strict: u may be nil here" */ .Path = "x"
}
