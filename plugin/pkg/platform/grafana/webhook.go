package grafana

import (
	"context"
	"net/http"
	"net/url"
	"strings"
)

// Token is the service account token the client calls Grafana with.
func (c *Client) Token() string { return c.token }

// Identity is who Grafana says the client's token is (GET /api/user).
type Identity struct {
	Login string `json:"login"`
	// UID is "service-account:<id>" for a service account and the user's own uid for a person
	UID string `json:"uid"`
}

// IsServiceAccount is whether Grafana says this is a service account, not a person.
func (i Identity) IsServiceAccount() bool { return strings.HasPrefix(i.UID, "service-account:") }

// Whoami is the identity of the client's token.
func (c *Client) Whoami(ctx context.Context) (Identity, error) {
	var me Identity
	err := c.Do(ctx, http.MethodGet, "/api/user", nil, &me)
	return me, err
}

// ContactPoint is a webhook contact point as the provisioning API has it.
type ContactPoint struct {
	UID                   string         `json:"uid,omitempty"`
	Name                  string         `json:"name"`
	Type                  string         `json:"type"`
	Settings              map[string]any `json:"settings"`
	DisableResolveMessage bool           `json:"disableResolveMessage"`
}

// FindContactPoint is the contact point with that name; nil when there is none (alert.notifications.receivers:read).
func (c *Client) FindContactPoint(ctx context.Context, name string) (*ContactPoint, error) {
	var rows []ContactPoint
	if err := c.Do(ctx, http.MethodGet, "/api/v1/provisioning/contact-points?name="+url.QueryEscape(name), nil, &rows); err != nil {
		return nil, err
	}
	for _, r := range rows {
		if strings.EqualFold(r.Name, name) {
			return &r, nil
		}
	}
	return nil, nil
}

// PutContactPoint creates the contact point (alert.notifications.receivers:create), or, when it exists, replaces it
// (:write).
func (c *Client) PutContactPoint(ctx context.Context, cp ContactPoint, exists bool) error {
	if exists {
		return c.Do(ctx, http.MethodPut, "/api/v1/provisioning/contact-points/"+url.PathEscape(cp.UID), cp, nil)
	}
	return c.Do(ctx, http.MethodPost, "/api/v1/provisioning/contact-points", cp, nil)
}
