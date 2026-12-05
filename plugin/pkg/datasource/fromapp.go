package datasource

import (
	"context"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
)

// fromApp says whether the query is the app's own: made as the app's managed service account (Grafana names it
// sa-<org>-extsvc-<plugin ID>), not by a person's dashboard or API call. What a query asks for that costs the source
// (`fresh`: the source's own current states) is honored for the app only.
func fromApp(ctx context.Context) bool {
	u := backend.UserFromContext(ctx)
	return u != nil && strings.HasPrefix(u.Login, "sa-") && strings.HasSuffix(u.Login, "-extsvc-"+ids.AppID)
}
