package notify

import (
	"context"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

func TestSanitizeUsesTheExternalURLAndPortalLinksOnly(t *testing.T) {
	ctx := WithExternalURL(context.Background(), "https://grafana.example")
	p := card.Payload{ExternalURL: "https://evil.example", Alerts: []card.Alert{
		{Labels: map[string]string{"azure_alert_url": "https://evil.example/x"}},
		{Labels: map[string]string{"azure_alert_url": "https://portal.azure.com/#view/a"}},
		{Labels: map[string]string{"azure_alert_url": "https://portal.azure.com.evil.example/"}},
		{Labels: map[string]string{"azure_model_url": "https://evil.example/"}},
		{Labels: map[string]string{"azure_model_url": "https://portal.azure.com/#@t/resource/m"}},
	}}
	sanitize(ctx, &p)
	if p.ExternalURL != "https://grafana.example" {
		t.Errorf("externalURL = %q", p.ExternalURL)
	}
	for i, want := range []string{"", "https://portal.azure.com/#view/a", ""} {
		if got := p.Alerts[i].Labels["azure_alert_url"]; got != want {
			t.Errorf("alert %d azure_alert_url = %q, want %q", i, got, want)
		}
	}
	if p.Alerts[3].Labels["azure_model_url"] != "" || p.Alerts[4].Labels["azure_model_url"] == "" {
		t.Errorf("azure_model_url: %v, %v", p.Alerts[3].Labels, p.Alerts[4].Labels)
	}
}
