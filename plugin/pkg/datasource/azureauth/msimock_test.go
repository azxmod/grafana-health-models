package azureauth

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"time"

	"os"
	"path/filepath"
	"testing"

	"github.com/grafana/grafana-azure-sdk-go/v2/azcredentials"
	"github.com/grafana/grafana-azure-sdk-go/v2/azsettings"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
)

func TestUseMSIMock(t *testing.T) {
	t.Setenv("IDENTITY_ENDPOINT", "")
	t.Setenv("IDENTITY_HEADER", "")

	// Not configured (Azure): the platform's variables stay as they are
	t.Setenv(MSIMockEndpointEnv, "")
	t.Setenv("IDENTITY_ENDPOINT", "http://platform/msi/token")
	if err := useMSIMock(); err != nil || os.Getenv("IDENTITY_ENDPOINT") != "http://platform/msi/token" {
		t.Fatalf("unconfigured: %v, %q", err, os.Getenv("IDENTITY_ENDPOINT"))
	}

	secret := filepath.Join(t.TempDir(), "s.secret")
	t.Setenv(MSIMockEndpointEnv, "http://host.docker.internal:9777/msi/token")
	t.Setenv(MSIMockSecretFileEnv, secret)
	if err := useMSIMock(); err == nil {
		t.Error("a missing secret file was accepted")
	}

	if err := os.WriteFile(secret, []byte("abc123\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := useMSIMock(); err != nil {
		t.Fatal(err)
	}
	if got := os.Getenv("IDENTITY_ENDPOINT"); got != "http://host.docker.internal:9777/msi/token" {
		t.Errorf("IDENTITY_ENDPOINT = %q", got)
	}
	if got := os.Getenv("IDENTITY_HEADER"); got != "abc123" {
		t.Errorf("IDENTITY_HEADER = %q", got)
	}
}

func TestNewHTTPClientNeedsCredentials(t *testing.T) {
	if _, err := (&signer{}).NewHTTPClient("https://api.loganalytics.io/.default", "https://api.loganalytics.io"); err == nil {
		t.Error("a client without credentials made an authenticated client")
	}
}

// The client signs in only for requests to allowedBase: another host gets nothing, not even a request with a token.
func TestNewHTTPClientRefusesOtherHosts(t *testing.T) {
	var got atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.Add(1)
	}))
	defer srv.Close()
	c := &signer{
		azureSettings: &azsettings.AzureSettings{Cloud: azsettings.AzurePublic},
		credentials:   &azcredentials.AzureClientSecretCredentials{AzureCloud: azsettings.AzurePublic, TenantId: "t", ClientId: "c", ClientSecret: "s"},
	}
	hc, err := c.NewHTTPClient("https://api.loganalytics.io/.default", "https://api.loganalytics.io")
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := hc.Get(srv.URL); err == nil {
		resp.Body.Close()
		t.Error("a request to another host succeeded")
	}
	if got.Load() != 0 {
		t.Errorf("another host received %d request(s)", got.Load())
	}
}

func TestNewHTTPClientRefusesLooseAllowedBase(t *testing.T) {
	c := &signer{credentials: &azcredentials.AzureManagedIdentityCredentials{}, azureSettings: &azsettings.AzureSettings{}}
	for _, base := range []string{"http://api.loganalytics.io", "https://*.loganalytics.io", "https://api.loganalytics.io/v1", "api.loganalytics.io", ""} {
		if _, err := c.NewHTTPClient("https://api.loganalytics.io/.default", base); err == nil {
			t.Errorf("allowedBase %q accepted", base)
		}
	}
}

// Through the real credential: a managed identity endpoint nothing listens on fails the request with the sign-in's
// reason, in a few seconds, and names no address.
func TestGatedClientFailsWithTheSignInReason(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	t.Setenv("IDENTITY_ENDPOINT", "http://"+addr+"/msi/token")
	t.Setenv("IDENTITY_HEADER", "secret")
	c := &signer{
		azureSettings: &azsettings.AzureSettings{Cloud: azsettings.AzurePublic, ManagedIdentityEnabled: true},
		credentials:   &azcredentials.AzureManagedIdentityCredentials{},
		rmBase:        "https://management.azure.com",
	}
	c.gate = gateFor(c.credentials)
	hc, err := c.NewHTTPClient("https://management.azure.com/.default", "https://management.azure.com")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, err = hc.Get("https://management.azure.com/subscriptions")
	if err == nil || !strings.Contains(err.Error(), azure.SignInMarker) || strings.Contains(err.Error(), addr) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
	if c.SignInProblem() == "" {
		t.Error("no problem reported")
	}
}

// The service sign-ins are gated; the user's identity is not (its tokens differ per user).
func TestGateFor(t *testing.T) {
	for name, c := range map[string]struct {
		cred azcredentials.AzureCredentials
		want bool
	}{
		"managed identity":  {&azcredentials.AzureManagedIdentityCredentials{}, true},
		"workload identity": {&azcredentials.AzureWorkloadIdentityCredentials{}, true},
		"client secret":     {&azcredentials.AzureClientSecretCredentials{}, true},
		"current user":      {&azcredentials.AadCurrentUserCredentials{}, false},
		"client secret obo": {&azcredentials.AzureClientSecretOboCredentials{}, false},
	} {
		if got := gateFor(c.cred) != nil; got != c.want {
			t.Errorf("%s: gated = %v, want %v", name, got, c.want)
		}
	}
	if g := gateFor(&azcredentials.AzureManagedIdentityCredentials{}); g.Label != "managed identity" {
		t.Errorf("label = %q", g.Label)
	}
	if (&signer{}).SignInProblem() != "" {
		t.Error("an ungated signer reports a problem")
	}
}
