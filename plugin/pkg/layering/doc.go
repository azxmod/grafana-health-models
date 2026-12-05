// Package layering tests the direction of the imports between the backend's layers (docs/contributing/design/packages.md).
//
// Start here: layering_test.go. It lists every package under pkg with `go list -json` and fails when a package
// imports one in a higher layer, when a feature imports another feature, or when a source, the datasource or the Azure
// clients import any of the app's layers.
//
// The layers, lowest first: healthmodels, platform, notify, channels, features, app (cmd is above all). Test helper
// packages (names ending in test) may be imported across features. The exceptions are in the test, each with the
// reason.
//
// Must not import: nothing of the plugin (it reads the packages' import lists, it does not load them).
package layering
