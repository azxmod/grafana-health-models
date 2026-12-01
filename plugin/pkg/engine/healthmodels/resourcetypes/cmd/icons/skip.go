package main

// skip names the SVGs in Grafana's bundle that are left out. The icons we use are the ones in the bundle's `unicons`
// folder drawn in the Unicons style by IconScout (credited in THIRD-PARTY-NOTICES.md), copied from `@grafana/ui`
// (Grafana Labs, Apache-2.0 per its package.json). The folder also holds Grafana's own drawings, third-party brand
// marks and one Font Awesome icon (`vial`, CC BY 4.0), whose licenses and trademarks differ; they are left out. A
// Grafana upgrade that adds such a file shows up in the output until it is listed here.
var skip = map[string]bool{
	// Grafana's own marks and drawings, and AI products' marks
	"ai-sparkle": true, "anthropic-logo": true, "bars-clock": true, "checkbox-multiple": true, "cloud-database-tree": true,
	"cursor-logo": true, "database-observability": true, "filter-minus": true, "filter-plus": true,
	"github-copilot-logo": true, "k6": true, "message-sparkles": true, "open-telemetry": true, "pages": true,
	"scim": true, "sigil": true, "workflows": true,
	// third-party brand marks
	"bitbucket": true, "git": true, "github-enterprise": true, "kubernetes": true, "slack": true,
	// Font Awesome Free (CC BY 4.0)
	"vial": true,
}
