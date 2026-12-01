package alerts

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/dstest"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestFiredAlertFrames(t *testing.T) {
	alerts := []healthmodels.Alert{
		{ID: "/alerts/a1", EntityName: "orders", Entity: "Orders", Severity: "Sev1", Condition: "Fired",
			Description: "Orders are slow.", SourceCreatedID: "m-k_orders_Degraded_1792503563791",
			Fired: time.Date(2026, 10, 22, 14, 12, 3, 0, time.FixedZone("CEST", 2*3600)), TenantID: "00000000-0000-0000-0000-00000000000A"},
		{ID: "/alerts/a2", EntityName: "orders", Condition: "Resolved"},
	}
	m := healthmodels.Model{ID: "/m/shop", Name: "shop"}
	f := firedAlertFrames([]firedAlert{{alerts[0], m}, {alerts[1], m}})
	if len(f) != 1 {
		t.Fatalf("frames = %d, want only the fired alert", len(f))
	}
	l := dstest.Col(f[0], "Alert").Labels
	if l["state"] != "Degraded" || l["commitment"] != "Orders" || l["severity"] != "Sev1" || !strings.HasPrefix(l["azure_alert_url"], "https://portal.azure.com/#@00000000-0000-0000-0000-00000000000a/view/") ||
		!strings.HasSuffix(l["azure_alert_url"], "%2Falerts%2Fa1") ||
		l["azure_model_url"] != "https://portal.azure.com/#@00000000-0000-0000-0000-00000000000a/resource/m/shop" ||
		l["model"] != "shop" || l["model_id"] != "/m/shop" || l["fired"] != "2026-10-22T12:12:03Z" || l["source"] != "azure" {
		t.Errorf("labels = %v", l)
	}
	if f[0].Meta == nil || f[0].Meta.Type != data.FrameTypeNumericMulti {
		t.Error("frames must declare numeric-multi for alerting")
	}
}

func TestFiredAlertFramesForCustomAlerts(t *testing.T) {
	a := healthmodels.Alert{ID: "custom/shop/alerts/web/Unhealthy/1", EntityName: "web", Entity: "Web", Severity: "Sev1", Condition: "Fired",
		SourceCreatedID: "shop-custom_web_Unhealthy_1", Fired: time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC), NoSourceLinks: true, NoModelLink: true, Source: "grafana"}
	f := firedAlertFrames([]firedAlert{{a, healthmodels.Model{ID: "custom/shop", Name: "shop"}}})
	l := dstest.Col(f[0], "Alert").Labels
	if l["state"] != "Unhealthy" || l["model_id"] != "custom/shop" || l["commitment"] != "Web" || l["fired"] == "" || l["source"] != "grafana" {
		t.Errorf("labels = %v", l)
	}
	for _, k := range []string{"azure_alert_url", "azure_model_url", "azure_state", "azure_alert_id"} {
		if _, ok := l[k]; ok {
			t.Errorf("a custom alert has the label %s", k)
		}
	}
}

func TestAlertsFrame(t *testing.T) {
	resolved := time.Date(2026, 10, 20, 20, 23, 0, 0, time.UTC)
	f := alertsFrame("m", []healthmodels.Alert{
		{Fired: resolved.Add(-8 * time.Minute), Resolved: &resolved, EntityName: "e1", Entity: "Entity one", Severity: "Sev2", Condition: "Resolved"},
		{Fired: resolved, EntityName: "e2", Severity: "Sev0", Condition: "Fired"},
	})
	if f.Rows() != 2 || dstest.Col(f, "Entity").At(1).(string) != "e2" {
		t.Fatalf("alerts frame = %v", f)
	}
	// How an incident ended is its Ending column
	ended := alertsFrame("m", []healthmodels.Alert{{Fired: resolved, Resolved: &resolved, EntityName: "e1", Condition: "Resolved", Ending: "paused"}})
	field, _ := ended.FieldByName("Ending")
	if field == nil || field.At(0).(string) != "paused" {
		t.Errorf("Ending = %v", field)
	}
}

func TestPostedAlerts(t *testing.T) {
	models := []healthmodels.Model{
		{ID: "/m/shop", Name: "shop"},
		{ID: "/m/muted", Name: "muted"},
		{ID: "/m/paused", Name: "paused"},
	}
	alerts := []healthmodels.Alert{
		{ID: "1", ModelID: "/M/SHOP", EntityName: "checkout", Condition: "Fired"},
		{ID: "2", ModelID: "/m/shop", EntityName: "web", Condition: "Fired"},
		{ID: "3", ModelID: "/m/shop", EntityName: "checkout", Condition: "Resolved"},
		{ID: "4", ModelID: "/m/muted", EntityName: "checkout", Condition: "Fired"},
		{ID: "5", ModelID: "/m/paused", EntityName: "checkout", Condition: "Fired"},
		{ID: "6", ModelID: "/m/not-visible", EntityName: "checkout", Condition: "Fired"},
	}
	ids := func(p []firedAlert) (out []string) {
		for _, a := range p {
			out = append(out, a.ID)
		}
		return out
	}
	no := func(string) bool { return false }
	// muted and paused have their notifications off
	posting := func(id string) bool { return id != "/m/muted" && id != "/m/paused" }
	if all := postedAlerts(alerts, models, posting); strings.Join(ids(all), ",") != "1,2" {
		t.Errorf("all = %v; want 1,2 (fired, visible, notifications on)", ids(all))
	}
	// A model with its notifications off fires nothing, so its open cards resolve
	if off := postedAlerts(alerts, models, no); len(off) != 0 {
		t.Errorf("notifications off = %v; want none", ids(off))
	}
}

// Grafana's state history stores each label as an annotation tag and skips a value over 512 characters: the free
// text is cut, and the links and IDs of the longest names Azure allows (resource group 90, model 64, entity names)
// fit by themselves.
func TestFiredAlertLabelsFitGrafanasTagStorage(t *testing.T) {
	rg, name := strings.Repeat("g", 90), strings.Repeat("m", 64)
	modelID := "/subscriptions/00000000-0000-0000-0000-00000000000a/resourceGroups/" + rg + "/providers/Microsoft.CloudHealth/healthmodels/" + name
	tenant := "00000000-0000-0000-0000-00000000000A"
	a := healthmodels.Alert{
		ID:         "/subscriptions/00000000-0000-0000-0000-00000000000a/resourceGroups/" + rg + "/providers/Microsoft.AlertsManagement/alerts/00000000-0000-0000-0000-00000000000b",
		EntityName: strings.Repeat("e", 100), Entity: strings.Repeat("Ü", 800), Severity: "Sev1", Condition: "Fired",
		Description: strings.Repeat("A long description. ", 100), SourceCreatedID: "m-k_orders_Unhealthy_1792503563791",
		Fired: time.Now(), TenantID: tenant, State: "Acknowledged",
	}
	f := firedAlertFrames([]firedAlert{{a, healthmodels.Model{ID: modelID, Name: strings.Repeat("n", 700)}}})
	for k, v := range dstest.Col(f[0], "Alert").Labels {
		if n := utf8.RuneCountInString(v); n > healthmodels.MaxLabelRunes || utf8.RuneCountInString(k) > 100 {
			t.Errorf("label %s has %d characters", k, n)
		}
	}
	// All the tags together (key:value, JSON encoded, as the historian counts) fit the largest budget Grafana allows
	// ([annotations] tags_length, 4096; the default 500 is too small for any real alert, see docs/notifications)
	if n := tagsLength(dstest.Col(f[0], "Alert").Labels); n > maxTagsLength {
		t.Errorf("the labels as tags are %d bytes; Grafana's largest tags_length is %d", n, maxTagsLength)
	}
	if d := dstest.Col(f[0], "Alert").Labels["description"]; !strings.HasSuffix(d, "…") {
		t.Errorf("description %q; want it cut with an ellipsis", d[len(d)-20:])
	}
	// A description that fits stays as it is: the alert's identity doesn't change
	a.Description = strings.Repeat("x", healthmodels.MaxLabelRunes)
	if d := dstest.Col(firedAlertFrames([]firedAlert{{a, healthmodels.Model{ID: modelID, Name: "m"}}})[0], "Alert").Labels["description"]; d != a.Description {
		t.Errorf("a description of %d characters was changed", len(a.Description))
	}
}

// maxTagsLength is the largest [annotations] tags_length Grafana accepts.
const maxTagsLength = 4096

// tagsLength is what Grafana's state historian counts against tags_length: the labels as "key:value" tags (colons in
// them replaced by underscores), JSON encoded as an array.
func tagsLength(labels data.Labels) int {
	tags := make([]string, 0, len(labels))
	for k, v := range labels {
		tags = append(tags, strings.ReplaceAll(k, ":", "_")+":"+strings.ReplaceAll(v, ":", "_"))
	}
	b, _ := json.Marshal(tags)
	return len(b)
}

// A typical alert's labels are over Grafana's default tags_length (500), so the historian warns for each one it leaves
// out; the image's and the stack's grafana.ini raise it.
func TestTypicalFiredAlertLabelsNeedAHigherTagsLength(t *testing.T) {
	modelID := "/subscriptions/00000000-0000-0000-0000-00000000000a/resourceGroups/rg-shop/providers/Microsoft.CloudHealth/healthmodels/example-shop"
	a := healthmodels.Alert{
		ID:         "/subscriptions/00000000-0000-0000-0000-00000000000a/resourceGroups/rg-shop/providers/Microsoft.AlertsManagement/alerts/00000000-0000-0000-0000-00000000000b",
		EntityName: "Checkout", Severity: "Sev1", Condition: "Fired", Description: "Checkout is Unhealthy",
		SourceCreatedID: "m-k_orders_Unhealthy_1792503563791", Fired: time.Now(), TenantID: "00000000-0000-0000-0000-00000000000A", State: "New",
	}
	f := firedAlertFrames([]firedAlert{{a, healthmodels.Model{ID: modelID, Name: "example-shop"}}})
	if n := tagsLength(dstest.Col(f[0], "Alert").Labels); n <= 500 || n > maxTagsLength {
		t.Errorf("the labels as tags are %d bytes", n)
	}
}
