// Package routes is what a feature takes to mount its resources: the middleware the app puts around the handlers that
// read or write the operations and records. A feature's Routes(mux, routes.Wrap) says which of its handlers read and
// which write; pkg/app decides what reading and writing wait for (the state's lock, a reload of the records), so a
// feature never imports the app.
//
// Must not import: anything of this module.
package routes

import "net/http"

// Wrap is the middleware for the two kinds of resource.
type Wrap struct {
	// Reads wraps a handler that reads the records: while another instance holds the state, the kinds that changed
	// are read again from it first
	Reads func(http.HandlerFunc) http.HandlerFunc
	// Writes wraps a handler that may write the state: it waits for this instance to hold it
	Writes func(http.HandlerFunc) http.HandlerFunc
}

// Plain is a Wrap that adds nothing (tests, and a feature mounted by itself).
var Plain = Wrap{Reads: identity, Writes: identity}

func identity(h http.HandlerFunc) http.HandlerFunc { return h }
