package notify

import (
	"context"
	"fmt"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
)

// A notification held back by a mute or a maintenance window is kept by its keys only (records.HeldRef): when nothing
// holds it any more, what of its group still fires now is read through FiringNow (Grafana's Alertmanager in the plugin) and posted;
// nothing is posted when it all resolved meanwhile.

// stillFiring is what of the held group fires now, as a notification; ok false when nothing does.
func (n *Notifier) stillFiring(ctx context.Context, h records.HeldRef) (p card.Payload, ok bool, err error) {
	read := n.firingNow
	if read == nil {
		return card.Payload{}, false, fmt.Errorf("the plugin has no Grafana access (service account) to read what still fires")
	}
	alerts, err := read(ctx, h.Labels())
	if err != nil || len(alerts) == 0 {
		return card.Payload{}, false, err
	}
	return card.Payload{Status: "firing", ExternalURL: h.ExternalURL, Alerts: alerts}, true, nil
}
