package card

import (
	"strings"
	"testing"
)

func readError(uid, name string) Payload {
	a := Alert{Status: "firing", Labels: map[string]string{"alertname": "DatasourceError", "datasource_uid": uid},
		Annotations: map[string]string{"Error": "AADSTS7000215: invalid client secret", "datasource": name}}
	return Payload{Alerts: []Alert{a}}
}

// Each datasource has its own "can't read" card: the provisioned datasource's keeps the group it always had, another's
// carries its UID; the card names the datasource when there are several, and links its own errors rule.
func TestEachDatasourceHasItsOwnReadErrorCard(t *testing.T) {
	if got := GroupKey(readError("", "")); got != "DatasourceError" {
		t.Errorf("a single datasource's group = %q", got)
	}
	if got := GroupKey(readError("azxmod-healthmodels-datasource", "AzX")); got != "DatasourceError" {
		t.Errorf("the provisioned datasource's group = %q", got)
	}
	g := GroupKey(readError("tenant-b", "Tenant B"))
	if g != "DatasourceError|tenant-b" || DatasourceOfGroup(g) != "tenant-b" || DatasourceOfGroup("DatasourceError") != "" ||
		DatasourceOfGroup("model|entity") != "" {
		t.Errorf("group %q, datasource %q", g, DatasourceOfGroup(g))
	}
	if ModelOfGroup(TeamGroup("7", g)) != "DatasourceError" {
		t.Errorf("a team's group %q", TeamGroup("7", g))
	}
	s := cardJSON(t, readError("tenant-b", "Tenant B"), GraphImage{})
	for _, want := range []string{`"text":"Grafana can't read Azure (Tenant B)"`, `/alerting/grafana/` + "azxmod-healthmodels-errors-"} {
		if !strings.Contains(s, want) {
			t.Errorf("card lacks %s:\n%s", want, s)
		}
	}
	if single := cardJSON(t, readError("", ""), GraphImage{}); !strings.Contains(single, `"text":"Grafana can't read Azure"`) {
		t.Errorf("a single datasource's card names none:\n%s", single)
	}
}
