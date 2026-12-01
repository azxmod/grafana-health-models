// Package dashboards holds the app's generated dashboards: the Health model dashboard (*.json, v2
// resources), the library panels (library/*.json), written by plugin/dashboards/main.go (go -C plugin/dashboards run .), never by
// hand. pkg/features/install installs them. It is a package of its own because go:embed can't reach a parent directory:
// the JSON stays where the generator and check.sh expect it, and install embeds it through this package.
package dashboards

import "embed"

// Files are the dashboards (*.json), the library panels (library/*.json).
//
//go:embed *.json library/*.json
var Files embed.FS
