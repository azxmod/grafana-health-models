// Package dbtest opens the plugin's database for tests: an empty SQLite file in the test's temporary folder.
//
// Start here: DB.
//
// Must not import: anything outside pkg/engine/db. Non-test code must not import it. The state's tests use
// state/statetest, which also reaches the server engines; db's own tests (package db) cannot use this package.
package dbtest
