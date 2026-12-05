package dsroute

import (
	"context"
	"slices"
)

// Gone is whether Grafana's list of the datasources of the type, read now, lacks the UID (a list that can't be read
// says no, and so does no router: the app without Grafana access).
func (r *Router) Gone(ctx context.Context, uid string) bool {
	if r == nil {
		return false
	}
	list, err := r.Datasources(ctx)
	return err == nil && len(list) > 0 && !slices.ContainsFunc(list, func(d Datasource) bool { return d.UID == uid })
}
