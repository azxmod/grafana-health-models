package graphdraw

import "github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/resourcetypes"

// iconKinds are the health model icon names (as in the portal) to Grafana icons (src/panel/icons.ts ICONS).
var iconKinds = map[string]string{
	"Resource":        "cube",
	"UserFlow":        "user",
	"SystemComponent": "apps",
	"Database":        "database",
	"SQLDatabase":     "database",
}

// cardIcon is the icon on a graph card (icons.ts cardIcon): the heart for a root, else the resource type's catalog icon,
// else the kind's.
func cardIcon(typeIcon, kind string, root bool) string {
	if root {
		return "heart-rate"
	}
	if _, ok := resourcetypes.IconPaths[typeIcon]; ok && typeIcon != "" {
		return typeIcon
	}
	if name, ok := iconKinds[kind]; ok {
		return name
	}
	return "cube"
}
