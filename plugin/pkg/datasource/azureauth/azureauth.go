// Package azureauth signs the datasource in to Azure from its settings: the credentials of jsonData.azureCredentials
// in grafana-azure-sdk-go's format (managed identity, workload identity, app registration), Grafana's [azure]
// settings and the cloud's endpoints, and hands the engine's Azure client (pkg/engine/azure) a Signer. On the
// developer's machine it points the managed identity at tools/msimock (msimock.go).
//
// Start here: azureauth.go (NewClient), msimock.go.
//
// Must not import: the app's layers (pkg/platform, pkg/features, pkg/app).
package azureauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/grafana/grafana-azure-sdk-go/v2/azcredentials"
	"github.com/grafana/grafana-azure-sdk-go/v2/azhttpclient"
	"github.com/grafana/grafana-azure-sdk-go/v2/azsettings"
	"github.com/grafana/grafana-azure-sdk-go/v2/aztokenprovider"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
)

// signer is the datasource's sign-in, for any audience (azure.Signer).
type signer struct {
	baseOpts      httpclient.Options
	azureSettings *azsettings.AzureSettings
	credentials   azcredentials.AzureCredentials
	// rmBase is Azure Resource Manager's scheme://host: its requests carry the rate-limit session header
	rmBase string
	// gate bounds and shares the token attempts of a service sign-in (managed identity, workload identity, app
	// registration): nil for the others
	gate *azure.TokenGate
}

// gateFor is the gate of a service sign-in (managed identity, workload identity, app registration); nil for the
// others: the user's identity has a token per user, which one gate would mix up.
func gateFor(credentials azcredentials.AzureCredentials) *azure.TokenGate {
	switch credentials.(type) {
	case *azcredentials.AzureManagedIdentityCredentials:
		return azure.NewTokenGate("managed identity")
	case *azcredentials.AzureWorkloadIdentityCredentials:
		return azure.NewTokenGate("workload identity")
	case *azcredentials.AzureClientSecretCredentials:
		return azure.NewTokenGate("app registration")
	}
	return nil
}

// SignInProblem is why the sign-in is failing, "" when it isn't.
func (c *signer) SignInProblem() string {
	if c.gate == nil {
		return ""
	}
	return c.gate.Problem()
}

// NewClient creates an ARM client from the datasource settings. jsonData.azureCredentials
// uses the grafana-azure-sdk format (managed identity, workload identity, app registration).
func NewClient(ctx context.Context, settings backend.DataSourceInstanceSettings) (*azure.Client, error) {
	jsonData := map[string]interface{}{}
	if len(settings.JSONData) > 1 {
		if err := json.Unmarshal(settings.JSONData, &jsonData); err != nil {
			return nil, fmt.Errorf("unable to read jsonData: %w", err)
		}
	}
	clientOpts, err := settings.HTTPClientOptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("error getting HTTP options: %w", err)
	}

	if err := useMSIMock(); err != nil {
		return nil, err
	}

	azureSettings, err := azsettings.ReadSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to read Azure settings from Grafana: %w", err)
	}
	credentials, err := azcredentials.FromDatasourceData(jsonData, settings.DecryptedSecureJSONData)
	if err != nil {
		return nil, err
	}
	if credentials == nil {
		if !azureSettings.ManagedIdentityEnabled {
			return nil, backend.DownstreamError(errors.New("no Azure credentials configured"))
		}
		credentials = &azcredentials.AzureManagedIdentityCredentials{}
	}
	if c, ok := credentials.(*azcredentials.AzureClientSecretCredentials); ok && c.ClientSecret == "" {
		return nil, backend.DownstreamError(errors.New("client secret is missing"))
	}

	cloudName, err := azcredentials.GetAzureCloud(azureSettings, credentials)
	if err != nil {
		return nil, err
	}
	cloud, err := azureSettings.GetCloud(cloudName)
	if err != nil {
		return nil, fmt.Errorf("the Azure cloud '%s' is not supported: %w", cloudName, err)
	}
	resourceManager, ok := cloud.Properties["resourceManager"]
	if !ok {
		return nil, fmt.Errorf("the Azure cloud '%s' has no 'resourceManager' endpoint", cloudName)
	}
	rm, err := url.Parse(resourceManager)
	if err != nil || rm.Scheme == "" || rm.Host == "" {
		return nil, fmt.Errorf("invalid resource manager endpoint '%s'", resourceManager)
	}
	baseURL := fmt.Sprintf("%s://%s", rm.Scheme, rm.Host)

	s := &signer{baseOpts: clientOpts, azureSettings: azureSettings, credentials: credentials, rmBase: baseURL}
	s.gate = gateFor(credentials)
	return azure.New(s, azure.Endpoints{ResourceManager: baseURL, LogAnalytics: cloud.Properties["logAnalytics"]}, credentials.AzureAuthType())
}

// NewHTTPClient returns an HTTP client that signs in with this client's credentials (managed identity, workload
// identity or app registration) for another audience: it adds a bearer token for scope (for example
// "https://api.loganalytics.io/.default") to requests to allowedBase (scheme://host) and refuses any other host.
// The token comes from the same credential, cached and renewed by grafana-azure-sdk-go. The engine's client counts the requests.
func (c *signer) NewHTTPClient(scope, allowedBase string) (*http.Client, error) {
	if c.credentials == nil {
		return nil, errors.New("client has no credentials")
	}
	if u, err := url.Parse(allowedBase); err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" || strings.Contains(u.Host, "*") {
		return nil, fmt.Errorf("allowedBase %q must be https://host, without a path or a wildcard", allowedBase)
	}
	opts := c.baseOpts
	opts.Middlewares = slices.Clone(opts.Middlewares)
	authOpts := azhttpclient.NewAuthOptions(c.azureSettings)
	// The rate-limit session header lets ARM tell apart requests from different Grafana users sharing one identity;
	// other services get no such header
	authOpts.AddRateLimitSession(scope == c.rmBase+"/.default")
	authOpts.Scopes([]string{scope})
	if err := authOpts.AllowedEndpoints([]string{allowedBase}); err != nil {
		return nil, err
	}
	if c.gate != nil {
		authOpts.AddTokenProvider(c.credentials.AzureAuthType(), c.gatedProvider)
	}
	azhttpclient.AddAzureAuthentication(&opts, authOpts, c.credentials)
	hc, err := httpclient.New(opts)
	if err != nil {
		return nil, err
	}
	return hc, nil
}

// gatedProvider is the SDK's token provider with the gate in front: one bounded attempt at a time, its failure kept
// for a while (engine/azure, tokengate.go).
func (c *signer) gatedProvider(settings *azsettings.AzureSettings, credentials azcredentials.AzureCredentials) (aztokenprovider.AzureTokenProvider, error) {
	inner, err := aztokenprovider.NewAzureAccessTokenProvider(settings, credentials, false)
	if err != nil {
		return nil, err
	}
	return gatedProvider{inner: inner, gate: c.gate}, nil
}

type gatedProvider struct {
	inner aztokenprovider.AzureTokenProvider
	gate  *azure.TokenGate
}

func (p gatedProvider) GetAccessToken(ctx context.Context, scopes []string) (string, error) {
	return p.gate.Token(ctx, scopes, p.inner.GetAccessToken)
}
