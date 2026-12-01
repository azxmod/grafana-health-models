package diagnostics

import (
	"context"
	"net/http"
	"regexp"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/slack"
	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/rendering"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/dbsetup"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// connectionStatus is what the Configuration page shows besides the settings (resource GET /connections): which secrets
// this instance really has (Grafana's secureJsonFields also counts a secret saved empty), and whether the Teams bot
// signs in.
type connectionStatus struct {
	Secrets map[string]bool `json:"secrets"`
	Bot     *botCheck       `json:"bot,omitempty"`
	// StateKey is set when the state encryption key is set but isn't a key (Message says why)
	StateKey *botCheck `json:"stateKey,omitempty"`
	// GrafanaURL is set when the Grafana address setting is refused (Message says why)
	GrafanaURL *botCheck `json:"grafanaUrl,omitempty"`
	// Email is the SMTP server's check (set only when the plugin has SMTP settings)
	Email *botCheck `json:"email,omitempty"`
	// Slack is the Slack bot token's check (auth.test; set only when the plugin has a token)
	Slack *botCheck `json:"slack,omitempty"`
	// Directory is the Entra ID directory's check: Microsoft Graph signs in and answers (set only when the plugin has the
	// setting)
	Directory *botCheck `json:"directory,omitempty"`
	// Database is the plugin's own database: engine, where, schema version, reachable or why not
	Database *dbsetup.Status `json:"database,omitempty"`
}

// botCheck is the Teams bot's sign-in: OK, or Entra's reason (an expired or wrong secret, an unknown app).
type botCheck struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
}

// HandleRenderStats answers GET /rendering/stats for Editors and Admins, like the Rendering tab that shows it: the
// records carry model IDs and the renderer's error text.
func (a *API) HandleRenderStats(w http.ResponseWriter, r *http.Request) {
	if !access.CanChange(backend.UserFromContext(r.Context())) {
		http.Error(w, "needs the Editor or Admin role", http.StatusForbidden)
		return
	}
	rendering.HandleStats(w, r)
}

// HandleConnections answers GET /connections for Editors and Admins, like GET /notifications. The bot's sign-in
// asks Entra for a token (azidentity keeps it, so a reload asks again only near its expiry) and posts nothing.
func (a *API) HandleConnections(w http.ResponseWriter, r *http.Request) {
	if !access.CanChange(backend.UserFromContext(r.Context())) {
		http.Error(w, "needs the Editor or Admin role", http.StatusForbidden)
		return
	}
	s := connectionStatus{Secrets: map[string]bool{
		"teamsBotAppSecret":          a.Conn.BotSecret != "",
		"databasePassword":           a.Conn.DatabasePassword,
		"imagesAccountKey":           a.Conn.Images.Key != "",
		"smtpPassword":               a.Conn.SMTP.Password != "",
		"slackBotToken":              a.Conn.SlackToken != "",
		"stateEncryptionKey":         a.Conn.StateKeySet,
		"directoryClientSecret":      a.Conn.Directory.Secret != "",
		"directoryClientCertificate": a.Conn.Directory.Certificate != "",
	}}
	if a.Conn.StateKeyErr != nil {
		s.StateKey = &botCheck{Message: a.Conn.StateKeyErr.Error()}
	}
	if a.Conn.GrafanaURLErr != nil {
		s.GrafanaURL = &botCheck{Message: a.Conn.GrafanaURLErr.Error()}
	}
	if a.Conn.SMTP.Configured() || a.Conn.SMTPErr != nil {
		s.Email = &botCheck{OK: true}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		if a.Conn.SMTPErr != nil {
			s.Email = &botCheck{Message: a.Conn.SMTPErr.Error()}
		} else if err := a.Conn.SMTP.Check(ctx); err != nil {
			s.Email = &botCheck{Message: err.Error()}
		}
	}
	if ch, ok := a.Posters[card.KindSlack].(*slack.Channel); ok {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		s.Slack = &botCheck{OK: true}
		if err := ch.SignIn(ctx); err != nil {
			s.Slack = &botCheck{Message: card.Explain(err)}
		}
	}
	if a.DirectoryCheck != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		s.Directory = &botCheck{OK: true}
		if err := a.DirectoryCheck(ctx); err != nil {
			s.Directory = &botCheck{Message: err.Error()}
		}
	}
	if a.Database != nil {
		c := a.Database.Check(r.Context())
		s.Database = &c
	}
	s.Bot = a.botSignIn(r.Context(), 0)
	reply.SendJSON(w, http.StatusOK, s)
}

// botSignIn is the Teams bot's sign-in check, nil when the app has no bot. A check made at most maxAge ago is reused
// (the Configuration page always asks anew, maxAge 0; Diagnostics takes the last one, so it asks Entra every few minutes).
func (a *API) botSignIn(ctx context.Context, maxAge time.Duration) *botCheck {
	ch, ok := a.Posters[card.KindTeams].(teams.BotChannel)
	if !ok {
		return nil
	}
	a.botMu.Lock()
	defer a.botMu.Unlock()
	if a.botSeen != nil && maxAge > 0 && time.Since(a.botAt) <= maxAge {
		return a.botSeen
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	res := &botCheck{OK: true}
	if err := ch.Bot.SignIn(ctx); err != nil {
		res = &botCheck{Message: entraReason(err)}
	}
	a.botSeen, a.botAt = res, time.Now()
	return res
}

// entraReason is the AADSTS line of an Entra sign-in error (e.g. "AADSTS7000222: The provided client secret keys
// for app … are expired"), else the error.
func entraReason(err error) string {
	if m := aadsts.FindString(err.Error()); m != "" {
		return m
	}
	return err.Error()
}

var aadsts = regexp.MustCompile(`AADSTS\d+:[^\r\n]*?(\.|$)`)
