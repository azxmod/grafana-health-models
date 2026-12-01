package resolve

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/notifytest"
)

func TestParseGroupInvertsGroupKey(t *testing.T) {
	alert := func(labels map[string]string) card.Payload {
		return card.Payload{Alerts: []card.Alert{{Status: "firing", Labels: labels}}}
	}
	for name, tc := range map[string]struct {
		p    card.Payload
		want group
	}{
		"a model's entity": {notifytest.On("checkout", "firing", "Unhealthy"), group{modelID: notifytest.ShopID, entity: "checkout"}},
		"can't read Azure": {alert(map[string]string{"alertname": "DatasourceError"}), group{readError: true}},
		"another datasource can't be read": {alert(map[string]string{"alertname": "DatasourceError", "datasource_uid": "tenant-b"}),
			group{readError: true, datasource: "tenant-b"}},
		"a test card": {alert(map[string]string{"model_id": "custom/online-shop", "entity": "web", "test": "true"}),
			group{test: true, modelID: "custom/online-shop", entity: "web"}},
		"a demo card": {alert(map[string]string{"model_id": "custom/online-shop", "entity": "web", "demo": "r1"}),
			group{demo: "r1", modelID: "custom/online-shop", entity: "web"}},
	} {
		if got := parseGroup(card.GroupKey(tc.p)); got != tc.want {
			t.Errorf("%s: parseGroup(%q) = %+v, want %+v", name, card.GroupKey(tc.p), got, tc.want)
		}
	}
}
