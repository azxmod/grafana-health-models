package teams

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckWorkflowURL(t *testing.T) {
	for link, ok := range map[string]bool{
		"https://prod-12.westeurope.logic.azure.com:443/workflows/abc/triggers/manual/paths/invoke?sig=s":   true,
		"https://abc.1a.environment.api.powerplatform.com:443/powerautomate/automations/direct/workflows/x": true,
		"https://PROD-1.UKSOUTH.LOGIC.AZURE.COM/workflows/abc":                                              true,
		"http://prod-12.westeurope.logic.azure.com/workflows/abc":                                           false,
		"https://logic.azure.com.evil.example/workflows/abc":                                                false,
		"https://evil.example/logic.azure.com":                                                              false,
		"https://user@prod-12.westeurope.logic.azure.com/x":                                                 false,
		"https://169.254.169.254/latest/meta-data":                                                          false,
		"https://localhost:3000/api":                                                                        false,
		"https://logic.azure.com/x":                                                                         false,
		"":                                                                                                  false,
	} {
		if err := CheckWorkflowURL(link); (err == nil) != ok {
			t.Errorf("%q: %v, want ok=%v", link, err, ok)
		}
	}
}

func TestWorkflowClientRefusesLoopbackAndRedirects(t *testing.T) {
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer srv.Close()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, srv.URL, nil)
	if resp, err := NewWorkflowClient().Do(req); err == nil {
		resp.Body.Close()
		t.Error("connected to a loopback address")
	}
	if hit {
		t.Error("the loopback server was called")
	}
}

func TestDeniedAddresses(t *testing.T) {
	for host, want := range map[string]bool{
		"10.1.2.3": true, "127.0.0.1": true, "169.254.169.254": true, "100.64.1.1": true, "0.1.2.3": true,
		"168.63.129.16": true, "172.20.0.1": true, "192.168.1.1": true, "::1": true, "fe80::1": true, "fd00::1": true,
		"64:ff9b::a00:1": true, "fe80::1%eth0": true, "::1%lo": true, "::ffff:10.0.0.1": true, "not an address": true,
		"20.50.60.70": false, "2603:1020::1": false, "100.63.0.1": false, "168.63.129.17": false,
	} {
		if got := denied(host); got != want {
			t.Errorf("denied(%q) = %v, want %v", host, got, want)
		}
	}
}

func TestWorkflowPostRefusesOtherHosts(t *testing.T) {
	if _, err := (Workflow{HTTP: NewWorkflowClient()}).Post(context.Background(), "https://evil.example/x", notice("Unhealthy")); err == nil {
		t.Error("posted to a host that is not a Workflow's")
	}
}

func TestWorkflowClientDoesNotFollowRedirects(t *testing.T) {
	c := NewWorkflowClient()
	if err := c.CheckRedirect(nil, nil); err != http.ErrUseLastResponse {
		t.Errorf("CheckRedirect = %v", err)
	}
}
