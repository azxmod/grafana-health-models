package install

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/ids"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

const (
	// CardContactPointUID is the uid of the contact point the app makes (CardContactPoint is its name)
	CardContactPointUID = "azx-card-webhook"
	notifyPath          = "/api/plugins/" + ids.AppID + "/resources/notify"
	tokenParam          = "k"
)

// Webhook makes sure the contact point CardContactPoint exists and posts to the app's notify resource signed in as the
// app's own service account, and returns that account's login, the one the notify resource accepts (besides Admins).
// Grafana won't let a plugin make a service account that can call plugin resources (it can't give a role higher than
// its own, None, and the role Viewer is what grants access to a plugin), so the contact point carries the app's token.
// The token lives only in the contact point, where Grafana encrypts it with its secret key. The contact point's URL
// holds a fingerprint of the token (?k=...): a contact point with another fingerprint, another URL or another
// authorization (the token changed, Grafana's address changed, someone edited it) is written again. It needs
// alert.notifications.receivers:read|create|write (plugin.json).
func Webhook(ctx context.Context, c *grafana.Client) (login string, err error) {
	me, err := c.Whoami(ctx)
	if err != nil {
		return "", fmt.Errorf("asking Grafana who the app is: %w", err)
	}
	if !me.IsServiceAccount() || me.Login == "" {
		return "", fmt.Errorf("the app isn't signed in to Grafana as a service account (Grafana says login %q, uid %q)", me.Login, me.UID)
	}
	cp, err := c.FindContactPoint(ctx, ids.CardContactPoint)
	if err != nil {
		return "", fmt.Errorf("reading the contact point %q: %w", ids.CardContactPoint, err)
	}
	if cp != nil && cp.UID != CardContactPointUID {
		return "", fmt.Errorf("a contact point named %q that the app didn't make is in the way", ids.CardContactPoint)
	}
	sum := sha256.Sum256([]byte(c.Token()))
	k := hex.EncodeToString(sum[:])[:16]
	if cp != nil && webhookWorks(*cp, k, c.BaseURL()) {
		return me.Login, nil
	}
	err = c.PutContactPoint(ctx, grafana.ContactPoint{
		UID: CardContactPointUID, Name: ids.CardContactPoint, Type: "webhook",
		Settings: map[string]any{
			"url": c.BaseURL() + notifyPath + "?" + tokenParam + "=" + k, "httpMethod": "POST",
			"authorization_scheme": "Bearer", "authorization_credentials": c.Token(),
		},
	}, cp != nil)
	if err != nil {
		return "", fmt.Errorf("writing the contact point %q: %w", ids.CardContactPoint, err)
	}
	return me.Login, nil
}

// webhookWorks is whether the contact point is as Webhook writes it, for this token (its fingerprint k) and Grafana's
// address.
func webhookWorks(cp grafana.ContactPoint, k, base string) bool {
	u, _ := cp.Settings["url"].(string)
	parsed, err := url.Parse(u)
	return err == nil && cp.Type == "webhook" && cp.Settings["authorization_scheme"] == "Bearer" &&
		strings.HasPrefix(u, base+notifyPath+"?") && parsed.Query().Get(tokenParam) == k
}
