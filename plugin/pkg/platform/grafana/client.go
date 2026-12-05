package grafana

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/config"

	"github.com/azxmod/grafana-health-models/pkg/grafanaurl"
)

// Client calls Grafana's HTTP API as the app's managed service account.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
	router  Router
}

// Router says which datasource a model is read through (pkg/platform/dsroute).
type Router interface {
	Route(ctx context.Context, modelID string) string
}

// UseRouter sets the router that sends a query with a modelId to the model's datasource; without one every query goes
// to the provisioned datasource.
func (c *Client) UseRouter(r Router) { c.router = r }

// New calls Grafana's API as the app's managed service account. jsonData is the app's settings: their grafanaUrl
// is the address to call Grafana at.
func New(ctx context.Context, jsonData []byte) (*Client, error) {
	cfg := config.GrafanaConfigFromContext(ctx)
	// Grafana's public URL (root_url) may not be reachable from Grafana's own host, for example behind an ingress
	// with an IP allow list, so the app's grafanaUrl setting can point the app at a local address.
	var s struct {
		GrafanaURL string `json:"grafanaUrl"`
	}
	_ = json.Unmarshal(jsonData, &s)
	appURL, err := grafanaurl.Parse(s.GrafanaURL)
	if err != nil {
		return nil, err
	}
	if appURL == "" {
		if appURL, err = cfg.AppURL(); err != nil {
			return nil, errors.New("Grafana's URL: " + err.Error())
		}
	}
	token, err := cfg.PluginAppClientSecret()
	if err != nil || token == "" {
		return nil, errors.New("no service account token: enable the externalServiceAccounts feature toggle and auth.managed_service_accounts_enabled")
	}
	return NewClient(appURL, token, &http.Client{Timeout: 90 * time.Second}), nil
}

// NewClient calls the Grafana at baseURL with the service account token (New reads both from the request).
func NewClient(baseURL, token string, client *http.Client) *Client {
	return &Client{baseURL: trimURL(baseURL), token: token, http: client}
}

// ErrNotFound is Grafana answering 404.
var ErrNotFound = errors.New("not found")

// Do sends body (nil: none) as JSON and decodes the answer into out (nil: ignored); an answer of 300 or more is
// an error with Grafana's message.
func (c *Client) Do(ctx context.Context, method, p string, body, out any) error {
	return c.Send(ctx, method, p, "application/json", body, out)
}

// Send is Do with another content type for the body (a merge patch).
func (c *Client) Send(ctx context.Context, method, p, contentType string, body, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+p, r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	// A large model's graph (the graph query) is the biggest answer
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode >= 300 {
		var msg struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(b, &msg)
		// Without a message (a failed query has its error in results.<refId>.error), the start of the answer
		if msg.Message == "" {
			msg.Message = fmt.Sprintf("%.200s", b)
		}
		return fmt.Errorf("%s %s: %s %s", method, p, resp.Status, msg.Message)
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}

// BaseURL is the address the client calls Grafana at.
func (c *Client) BaseURL() string { return c.baseURL }

func trimURL(u string) string { return strings.TrimRight(u, "/") }
