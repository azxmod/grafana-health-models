package datasource

import "github.com/azxmod/grafana-health-models/pkg/datasource/core"

// ds is the datasource over env with every view, as NewDatasource makes it.
func ds(env core.Env) *Datasource { return newDatasource(&env, nil) }

// dsWith is ds with the alerts' grace period tracked by ready.
func dsWith(env core.Env, ready *core.NotReadyTracker) *Datasource { return newDatasource(&env, ready) }
