package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const resources = "/api/plugins/azxmod-healthmodels-app/resources/"

// client talks to the Grafana's app resources (as admin) and to the custom demo's control API.
type client struct {
	grafana, auth, demo string
	http                *http.Client
}

// resource calls an app resource: a JSON body (nil for none) or, for the form resources (Handle, Mute), a form. It decodes
// a JSON answer into out (nil: ignored) and turns a status of 300 or more into an error with the resource's message.
func (c *client) resource(ctx context.Context, method, path string, body any, form url.Values, out any) error {
	var r io.Reader
	contentType := ""
	switch {
	case form != nil:
		r, contentType = strings.NewReader(form.Encode()), "application/x-www-form-urlencoded"
	case body != nil:
		b, _ := json.Marshal(body)
		r, contentType = bytes.NewReader(b), "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, method, c.grafana+resources+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", c.auth)
	req.Header.Set("X-Grafana-Org-Id", "1") // the form resources want what Grafana's frontend sends
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return c.send(req, out)
}

// demoPost is a control call to the custom demo.
func (c *client) demoPost(ctx context.Context, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.demo+path, nil)
	if err != nil {
		return err
	}
	return c.send(req, nil)
}

func (c *client) send(req *http.Request, out any) error {
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		var m struct {
			Message string `json:"message"`
			Error   string `json:"error"`
		}
		_ = json.Unmarshal(b, &m)
		msg := m.Message + m.Error
		if msg == "" {
			msg = strings.TrimSpace(string(b))
		}
		return fmt.Errorf("%s %s: HTTP %d: %.200s", req.Method, req.URL.Path, resp.StatusCode, msg)
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}
