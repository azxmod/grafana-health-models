package directory

import (
	"context"
	"crypto"
	"crypto/x509"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure/msimock"
)

// How the plugin gets its Microsoft Graph token (docs/administration/entra-groups.md).
const (
	// AuthManagedIdentity (scenario A): the managed identity Grafana runs as, in the tenant of the groups
	AuthManagedIdentity = "managedIdentity"
	// AuthFederated (scenario B): a multitenant app registration whose federated credential trusts the managed identity;
	// the token is asked in the tenant of the groups
	AuthFederated = "federated"
	// AuthSecret (scenario C): an app registration in the tenant of the groups, with a client secret
	AuthSecret = "secret"
	// AuthCertificate (scenario C, also an Entra External ID tenant): an app registration in the tenant of the groups,
	// with a certificate (PEM with its private key)
	AuthCertificate = "certificate"
)

const (
	graphScope = "https://graph.microsoft.com/.default"
	// exchangeScope is the audience of the managed identity's token that a federated credential trusts
	exchangeScope = "api://AzureADTokenExchange/.default"
)

// Config is where the people and groups are and how the plugin signs in there: the app's `directory` setting and its
// secret.
type Config struct {
	// TenantID is the tenant of the groups
	TenantID string
	// ClientID is the app registration (federated, secret)
	ClientID string
	// IdentityClientID is the user-assigned managed identity (managedIdentity, and the one that signs the assertion of
	// federated); empty: the system-assigned one
	IdentityClientID string
	Auth             string
	// Secret is the app registration's client secret (secret)
	Secret string
	// Certificate is the app registration's certificate and its unencrypted private key, in PEM (certificate)
	Certificate string
}

// groupID is an object ID: a GUID.
var groupID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// IsGroupID says whether s is an Entra ID object ID (a GUID), what a team's group is named by.
func IsGroupID(s string) bool { return groupID.MatchString(strings.TrimSpace(s)) }

// Configured says the settings name a way to sign in.
func (c Config) Configured() bool { return c.Auth != "" }

// Validate says what is wrong with the settings, nil when they can be used (or are not set).
func (c Config) Validate() error {
	switch c.Auth {
	case "", AuthManagedIdentity:
		return nil
	case AuthFederated:
		if c.TenantID == "" || c.ClientID == "" {
			return errors.New("the directory needs its tenant ID and the app's client ID for a federated credential")
		}
	case AuthSecret:
		if c.TenantID == "" || c.ClientID == "" || c.Secret == "" {
			return errors.New("the directory needs its tenant ID, the app's client ID and its secret")
		}
	case AuthCertificate:
		if c.TenantID == "" || c.ClientID == "" || c.Certificate == "" {
			return errors.New("the directory needs its tenant ID, the app's client ID and its certificate")
		}
		if _, _, err := azidentity.ParseCertificates([]byte(c.Certificate), nil); err != nil {
			return fmt.Errorf("the directory's certificate can't be read (PEM with the certificate and an unencrypted private key): %w", err)
		}
	default:
		return fmt.Errorf("the directory's auth is %s, %s, %s or %s, not %q", AuthManagedIdentity, AuthFederated, AuthSecret, AuthCertificate, c.Auth)
	}
	return nil
}

// Token is the Graph access token of the settings: the managed identity itself, the identity's token exchanged for the
// app's in the groups' tenant, or the app's own with its secret or certificate. azidentity keeps the token until it nears its expiry.
func (c Config) Token() (func(ctx context.Context) (string, error), error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if !c.Configured() {
		return nil, errors.New("the directory is not set up")
	}
	// Local development: the managed identity is the mock's (pkg/engine/azure/msimock)
	if c.Auth == AuthManagedIdentity || c.Auth == AuthFederated {
		if err := msimock.Use(); err != nil {
			return nil, err
		}
	}
	var cred azcore.TokenCredential
	var err error
	switch c.Auth {
	case AuthManagedIdentity:
		cred, err = managedIdentity(c.IdentityClientID)
	case AuthFederated:
		var mi azcore.TokenCredential
		if mi, err = managedIdentity(c.IdentityClientID); err == nil {
			assertion := func(ctx context.Context) (string, error) {
				t, err := mi.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{exchangeScope}})
				return t.Token, err
			}
			cred, err = azidentity.NewClientAssertionCredential(c.TenantID, c.ClientID, assertion, nil)
		}
	case AuthSecret:
		cred, err = azidentity.NewClientSecretCredential(c.TenantID, c.ClientID, c.Secret, nil)
	case AuthCertificate:
		var certs []*x509.Certificate
		var key crypto.PrivateKey
		if certs, key, err = azidentity.ParseCertificates([]byte(c.Certificate), nil); err == nil {
			cred, err = azidentity.NewClientCertificateCredential(c.TenantID, c.ClientID, certs, key, nil)
		}
	}
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context) (string, error) {
		t, err := cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{graphScope}})
		if err != nil {
			return "", errors.New(firstLine(err.Error()))
		}
		return t.Token, nil
	}, nil
}

func managedIdentity(clientID string) (azcore.TokenCredential, error) {
	opts := &azidentity.ManagedIdentityCredentialOptions{}
	if clientID != "" {
		opts.ID = azidentity.ClientID(clientID)
	}
	return azidentity.NewManagedIdentityCredential(opts)
}

// firstLine is the start of a multi-line azidentity error: its first line, without the response dump after it.
func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(line)
}
