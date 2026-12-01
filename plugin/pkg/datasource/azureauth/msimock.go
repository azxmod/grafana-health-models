package azureauth

import (
	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure/msimock"
)

const (
	// MSIMockEndpointEnv and MSIMockSecretFileEnv are the keys of the datasource's ini section (stack/grafana/grafana.ini)
	// that point the managed identity at tools/msimock on the developer's machine (pkg/engine/azure/msimock).
	MSIMockEndpointEnv   = msimock.EndpointEnv
	MSIMockSecretFileEnv = msimock.SecretFileEnv
)

// useMSIMock points the managed identity at the mock when the ini section names one (msimock.Use); the refusal is a
// downstream error.
func useMSIMock() error {
	if err := msimock.Use(); err != nil {
		return backend.DownstreamError(err)
	}
	return nil
}
