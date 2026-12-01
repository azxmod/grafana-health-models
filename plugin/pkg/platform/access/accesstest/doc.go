// Package accesstest is Grafana's teams for tests of what depends on who may do what: a fake team list and the
// Access built on it.
//
// Start here: Access, TeamList.
//
// Must not import: anything of pkg/app but access and grafana. Non-test code must not import it. The access
// package's own tests (package access) keep their own fake, as importing this package from there would be a cycle.
package accesstest
