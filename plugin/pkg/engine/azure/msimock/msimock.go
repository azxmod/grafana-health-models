// Package msimock points azidentity's managed identity at tools/msimock on the developer's machine. Grafana hands a
// plugin only the keys of its own ini section, as GF_PLUGIN_<KEY>, so the process never sees the IDENTITY_* variables
// Azure sets itself; two keys carry them: msimock_endpoint and msimock_secret_file, declared in the datasource's and
// the app's sections of stack/grafana/grafana.ini. Development only: the examples' ini sets neither.
package msimock

import (
	"fmt"
	"os"
	"strings"
)

const (
	// EndpointEnv and SecretFileEnv are the keys of the ini section as the plugin's process reads them
	EndpointEnv   = "GF_PLUGIN_MSIMOCK_ENDPOINT"
	SecretFileEnv = "GF_PLUGIN_MSIMOCK_SECRET_FILE"
)

// Use sets IDENTITY_ENDPOINT and IDENTITY_HEADER, which azidentity's ManagedIdentityCredential reads from the process
// environment (it then sends App Service style requests, with the header as the secret), when the ini section names a
// mock endpoint. Without the endpoint it does nothing: in Azure the platform sets both variables.
func Use() error {
	endpoint := strings.TrimSpace(os.Getenv(EndpointEnv))
	if endpoint == "" {
		return nil
	}
	file := strings.TrimSpace(os.Getenv(SecretFileEnv))
	raw, err := os.ReadFile(file)
	if file == "" || err != nil || strings.TrimSpace(string(raw)) == "" {
		return fmt.Errorf("the managed identity mock (%s) has no secret in %q: is tools/msimock running?", endpoint, file)
	}
	for k, v := range map[string]string{"IDENTITY_ENDPOINT": endpoint, "IDENTITY_HEADER": strings.TrimSpace(string(raw))} {
		if err := os.Setenv(k, v); err != nil {
			return err
		}
	}
	return nil
}
