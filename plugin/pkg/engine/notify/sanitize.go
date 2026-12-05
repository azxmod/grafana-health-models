package notify

import (
	"context"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// portalPrefix is where an alert's azure_alert_url and azure_model_url labels may point: they become buttons on the card.
const portalPrefix = "https://portal.azure.com/"

type externalURLKey struct{}

// WithExternalURL is ctx with the address the cards link to (in the plugin: Grafana's own, its root_url), which
// HandleNotify puts in place of the payload's externalURL. The plugin's caller of HandleNotify sets it.
func WithExternalURL(ctx context.Context, u string) context.Context {
	return context.WithValue(ctx, externalURLKey{}, u)
}

// ExternalURL is the external URL WithExternalURL put on ctx, "" without one.
func ExternalURL(ctx context.Context) string {
	u, _ := ctx.Value(externalURLKey{}).(string)
	return u
}

// sanitize drops what the payload says about places: its externalURL becomes the external URL of the request
// (WithExternalURL: Grafana's own address in the plugin; the links of the card and the Resolve and Mute pages are built
// on it), and an azure_alert_url or azure_model_url that isn't in the Azure portal is removed. Without one (the
// notifier's tests) the payload's externalURL stays.
func sanitize(ctx context.Context, p *card.Payload) {
	if u := ExternalURL(ctx); u != "" {
		p.ExternalURL = u
	}
	for i := range p.Alerts {
		for _, label := range []string{"azure_alert_url", "azure_model_url"} {
			if u := p.Alerts[i].Labels[label]; u != "" && !strings.HasPrefix(u, portalPrefix) {
				delete(p.Alerts[i].Labels, label)
			}
		}
	}
}
