package settings

import (
	"encoding/json"
	"errors"
	"net/mail"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/email"
	"github.com/azxmod/grafana-health-models/pkg/engine/directory"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/grafanaurl"
	"github.com/azxmod/grafana-health-models/pkg/platform/seal"
)

// Connections are how the app reaches other systems, from the app plugin's settings: the values in jsonData and the
// secrets in secureJsonData (Grafana hands both to the instance; a saved change makes a new one).
type Connections struct {
	// The Teams bot (pkg/engine/channels/teams): its app ID and tenant, and its secret
	BotAppID, BotTenantID, BotSecret string
	// SlackToken is the Slack app's bot token (xoxb-…, a secret); "": no Slack channel
	SlackToken string
	// TeamsTenantID: the tenant of the Teams channels when it is not the bot's (teamsTenantId)
	TeamsTenantID string
	// GrafanaURL is the address the app calls Grafana at (grafanaUrl; "": Grafana's own); GrafanaURLErr says why the
	// setting is refused (pkg/grafanaurl), which also fails every call to Grafana
	GrafanaURL    string
	GrafanaURLErr error
	// Images is the storage account of the cards' images
	Images notify.ImagesStorage
	// StateKey seals the secrets in the state (pkg/platform/seal); StateKeyErr says why the setting isn't a key
	StateKey    seal.Key
	StateKeyErr error
	// ImagesErr says a Teams images or Email images value is neither embedded nor linked (it counts as embedded)
	ImagesErr error
	// StateKeySet: the setting has a value, valid or not
	StateKeySet bool
	// SMTP is the email channel's server (smtpHost, smtpPort, smtpFrom, smtpFromName, smtpUser, smtpTls and the secret
	// smtpPassword); SMTPErr says why a setting is refused
	SMTP    email.Settings
	SMTPErr error
	// DatabasePassword: the database password is set (Database reads it)
	DatabasePassword bool
	// Directory is where the people and groups are and how the plugin signs in there (directory, and the secret
	// directoryClientSecret); DirectoryErr says why the setting is refused
	Directory    directory.Config
	DirectoryErr error
}

// Unset is a setting without its placeholder: a deployment that can't leave a secret empty (Container Apps refuses an
// empty one) passes "-".
func Unset(v string) string {
	if v = strings.TrimSpace(v); v == "-" {
		return ""
	}
	return v
}

// Parse reads the connections from the app's jsonData and secureJsonData.
func Parse(jsonData []byte, secure map[string]string) Connections {
	var s struct {
		BotAppID        string `json:"teamsBotAppId"`
		BotTenantID     string `json:"teamsBotTenantId"`
		TeamsTenantID   string `json:"teamsTenantId"`
		ImagesAccount   string `json:"imagesAccount"`
		ImagesContainer string `json:"imagesContainer"`
		GrafanaURL      string `json:"grafanaUrl"`
		SMTPHost        string `json:"smtpHost"`
		SMTPPort        any    `json:"smtpPort"`
		SMTPFrom        string `json:"smtpFrom"`
		SMTPFromName    string `json:"smtpFromName"`
		SMTPUser        string `json:"smtpUser"`
		SMTPTLS         string `json:"smtpTls"`
		Directory       struct {
			TenantID         string `json:"tenantId"`
			ClientID         string `json:"clientId"`
			IdentityClientID string `json:"identityClientId"`
			Auth             string `json:"auth"`
		} `json:"directory"`
	}
	_ = json.Unmarshal(jsonData, &s)
	rawKey := Unset(secure["stateEncryptionKey"])
	key, keyErr := seal.ParseKey(rawKey)
	gu, guErr := grafanaurl.Parse(s.GrafanaURL)
	smtpPort, smtpErr := parsePort(s.SMTPPort)
	if smtpErr != nil {
		smtpErr = errors.New("the SMTP port is not a port number")
	}
	tlsMode := strings.ToLower(Unset(s.SMTPTLS))
	if tlsMode != "" && tlsMode != email.TLSNone && tlsMode != email.TLSStart && tlsMode != email.TLSImplicit {
		smtpErr = errors.New("the SMTP TLS mode is none, starttls or tls")
	}
	if from := Unset(s.SMTPFrom); from != "" {
		if p, err := mail.ParseAddress(from); err != nil || p.Address != from {
			smtpErr = errors.New("the SMTP sender is not an email address")
		}
	}
	_, _, imagesErr := ImagesLinked(jsonData)
	dir := directory.Config{TenantID: Unset(s.Directory.TenantID), ClientID: Unset(s.Directory.ClientID),
		IdentityClientID: Unset(s.Directory.IdentityClientID), Auth: Unset(s.Directory.Auth), Secret: Unset(secure["directoryClientSecret"]), Certificate: Unset(secure["directoryClientCertificate"])}
	return Connections{
		Directory: dir, DirectoryErr: dir.Validate(),
		ImagesErr:  imagesErr,
		GrafanaURL: gu, GrafanaURLErr: guErr,
		SMTP: email.Settings{Host: Unset(s.SMTPHost), Port: smtpPort, From: Unset(s.SMTPFrom), FromName: Unset(s.SMTPFromName),
			User: Unset(s.SMTPUser), Password: Unset(secure["smtpPassword"]), TLS: tlsMode},
		SMTPErr:          smtpErr,
		DatabasePassword: Unset(secure["databasePassword"]) != "",
		StateKey:         key, StateKeyErr: keyErr, StateKeySet: rawKey != "",
		BotAppID: Unset(s.BotAppID), BotTenantID: Unset(s.BotTenantID), BotSecret: Unset(secure["teamsBotAppSecret"]),
		TeamsTenantID: Unset(s.TeamsTenantID), SlackToken: Unset(secure["slackBotToken"]),
		Images: notify.ImagesStorage{Account: Unset(s.ImagesAccount), Container: Unset(s.ImagesContainer),
			Key: Unset(secure["imagesAccountKey"])},
	}
}
