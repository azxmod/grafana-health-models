package settings

import "testing"

func TestParseDirectory(t *testing.T) {
	c := Parse([]byte(`{"directory":{"tenantId":" t ","clientId":"c","identityClientId":"-","auth":"secret"}}`), map[string]string{"directoryClientSecret": "s"})
	d := c.Directory
	if d.TenantID != "t" || d.ClientID != "c" || d.IdentityClientID != "" || d.Auth != "secret" || d.Secret != "s" || c.DirectoryErr != nil {
		t.Errorf("%+v, %v", d, c.DirectoryErr)
	}
	// A secret app registration without its secret is refused, and a directory left empty is none
	if c := Parse([]byte(`{"directory":{"tenantId":"t","clientId":"c","auth":"secret"}}`), nil); c.DirectoryErr == nil {
		t.Error("a missing secret was accepted")
	}
	if c := Parse([]byte(`{"directory":{"auth":""}}`), nil); c.Directory.Configured() || c.DirectoryErr != nil {
		t.Errorf("%+v, %v", c.Directory, c.DirectoryErr)
	}
	if c := Parse([]byte(`{"directory":{"auth":"password"}}`), nil); c.DirectoryErr == nil {
		t.Error("an unknown auth was accepted")
	}
}

func TestDirectoryCertificatePlaceholderIsUnset(t *testing.T) {
	c := Parse([]byte(`{"directory":{"auth":"managedIdentity"}}`), map[string]string{"directoryClientCertificate": "-"})
	if c.Directory.Certificate != "" {
		t.Errorf("certificate %q", c.Directory.Certificate)
	}
}
