// Package dbsetup opens the plugin's own database for the app: the connection is shared by the app instances of the
// process, opened in the background, and checked for the Configuration page.
//
// Start here: dbsetup.go (Open takes the process's database for a db.Config, Database is one instance's handle:
// Source for the state, Handle for the others, Check for the status, Close).
//
// Must not import: pkg/app, pkg/platform/settings (the caller passes the db.Config it read), pkg/datasource, pkg/engine/sources.
// It is not part of pkg/engine/db because it hands out the state's Source, and state imports db.
//
// Invariants:
//   - A settings save makes a new app instance every time: the instances of the process with the same settings
//     share one connection (the key is the settings, the password by its hash), so the new one finds the database
//     open and its migrations run, instead of connecting again.
//   - The connection closes when the last instance lets go, or as soon as it has opened if all had gone meanwhile.
//   - A database that doesn't open leaves the app running without it: the handle says why, and the next instance
//     tries again.
//   - Open returns at once; until the database has opened the state reads and writes nothing (it never falls back to memory).
package dbsetup
