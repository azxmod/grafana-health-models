package appdata

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// statusError is the app's answer that wasn't 200.
type statusError struct {
	code int
	text string
}

func (e statusError) Error() string { return e.text }

// getJSON is one GET of the app (or of Grafana's API) as the datasource's service account, its answer decoded into out.
type getJSON struct {
	HTTP    *http.Client
	Grafana Endpoint
	// Path is the address after Grafana's own: Resource("routes") for an app resource
	Path  string
	Query url.Values
	// Limit is how much of the answer is read
	Limit int64
	// Prefix starts the error of a failed call, a bad answer or an answer that isn't 200 ("reading X: "); not the error
	// of Grafana's address
	Prefix string
	// Who says who answered in the error of a status: "the plugin" when empty
	Who string
	// Status sees an answer that isn't 200 before it is an error: handled true ends the call with its err (nil: out
	// stays as it was)
	Status func(code int) (handled bool, err error)
	// Failed is told of an answer the app did not give (the call failed, or the status was not 200 and not handled), not
	// of a missing Grafana address or token or of a body that doesn't decode
	Failed func(err error)
}

// Resource is the path of one of the app's resources.
func Resource(path string) string { return "/api/plugins/" + AppID + "/resources/" + path }

func (g getJSON) get(ctx context.Context, out any) error {
	wrap := func(err error) error {
		if g.Prefix == "" {
			return err
		}
		return fmt.Errorf("%s%w", g.Prefix, err)
	}
	base, token, err := g.Grafana.GrafanaAccess(ctx)
	if err != nil {
		return err
	}
	u := base + g.Path
	if len(g.Query) > 0 {
		u += "?" + g.Query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := g.HTTP.Do(req)
	if err != nil {
		g.failed(err)
		return wrap(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, g.Limit))
	if res.StatusCode != http.StatusOK {
		if g.Status != nil {
			if handled, err := g.Status(res.StatusCode); handled {
				return err
			}
		}
		who := g.Who
		if who == "" {
			who = "the plugin"
		}
		err := statusError{res.StatusCode, fmt.Sprintf("%s answered %s: %s", who, res.Status, strings.TrimSpace(string(b)))}
		g.failed(err)
		return wrap(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		return wrap(err)
	}
	return nil
}

func (g getJSON) failed(err error) {
	if g.Failed != nil {
		g.Failed(err)
	}
}
