package azure

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const maxRetries = 3

// Client sends requests to Azure Resource Manager.
type Client struct {
	http     *http.Client
	baseURL  string
	AuthType string

	// logs is the client for the Log Analytics query API (logs.go), nil without a sign-in for it.
	logs     *http.Client
	logsBase string

	// obs watches the Resource Manager requests (observe.go)
	obs *observer
	// signer is asked for the sign-in's problem (SignInProblem)
	signer Signer
	// graph keeps the Resource Graph requests inside the quota (graphquota.go)
	graph *graphGate
	// retryDelay is the SDK's first back-off between retries; 0 keeps the SDK's own (tests make it tiny)
	retryDelay time.Duration
}

// SignInReporter is a Signer that says why its sign-in fails now (tokengate.go).
type SignInReporter interface{ SignInProblem() string }

// SignInProblem is why the sign-in to Azure has failed lately, "" when it hasn't or the Signer doesn't say.
func (c *Client) SignInProblem() string {
	if c == nil {
		return ""
	}
	if r, ok := c.signer.(SignInReporter); ok {
		return r.SignInProblem()
	}
	return ""
}

func newGraph(o *observer) *graphGate { return newGraphGate(func() time.Time { return o.now() }) }

// NewTestClient returns a client for an arbitrary base URL, for tests. The SDK retries 5xx after a millisecond, not
// seconds.
func NewTestClient(baseURL string, httpClient *http.Client) *Client {
	o := newObserver()
	return &Client{http: counted(httpClient, o), baseURL: strings.TrimSuffix(baseURL, "/"), obs: o, graph: newGraph(o), retryDelay: time.Millisecond}
}

// WithLogs is the client with a Log Analytics endpoint at baseURL, for tests.
func (c *Client) WithLogs(baseURL string, httpClient *http.Client) *Client {
	c.logs, c.logsBase = counted(httpClient, nil), strings.TrimSuffix(baseURL, "/")
	return c
}

// Signer makes HTTP clients that sign in to Azure for one audience: a bearer token for scope (for example
// "https://api.loganalytics.io/.default") on the requests to allowedBase (scheme://host), and nothing on any other
// host. The plugin's comes from the datasource's settings (pkg/datasource/azureauth: managed identity, workload
// identity, app registration); another program gives its own (azidentity).
type Signer interface {
	NewHTTPClient(scope, allowedBase string) (*http.Client, error)
}

// Endpoints are the Azure cloud's addresses as scheme://host: Azure Resource Manager, and Log Analytics ("": no
// signal charts from logs).
type Endpoints struct{ ResourceManager, LogAnalytics string }

// New is the ARM client that signs in through s at the endpoints; authType names the sign-in for the health check
// ("msi", "workloadidentity", "clientsecret").
func New(s Signer, e Endpoints, authType string) (*Client, error) {
	base := strings.TrimSuffix(e.ResourceManager, "/")
	hc, err := s.NewHTTPClient(base+"/.default", base)
	if err != nil {
		return nil, err
	}
	o := newObserver()
	c := &Client{http: counted(hc, o), baseURL: base, AuthType: authType, obs: o, signer: s, graph: newGraph(o)}
	// The Log Analytics API takes its own token (another audience): a second client, signed in the same way
	if logsBase := strings.TrimSuffix(e.LogAnalytics, "/"); logsBase != "" {
		lc, err := s.NewHTTPClient(logsBase+"/.default", logsBase)
		if err != nil {
			return nil, err
		}
		c.logs, c.logsBase = counted(lc, nil), logsBase
	}
	return c, nil
}

// Error is an ARM error response.
type Error struct {
	Status  int
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e.Code == "" {
		return fmt.Sprintf("Azure Resource Manager returned HTTP %d: %s", e.Status, e.Message)
	}
	return fmt.Sprintf("Azure Resource Manager returned HTTP %d (%s): %s", e.Status, e.Code, e.Message)
}

// Do sends a request to pathAndQuery (relative to the ARM endpoint, or an absolute nextLink on the
// same endpoint) and decodes the JSON response into out. Throttled requests (429) are retried,
// honoring Retry-After.
func (c *Client) Do(ctx context.Context, method, pathAndQuery string, body, out interface{}) error {
	target := c.baseURL + pathAndQuery
	if strings.HasPrefix(pathAndQuery, "https://") || strings.HasPrefix(pathAndQuery, "http://") {
		if !strings.HasPrefix(pathAndQuery, c.baseURL+"/") {
			return fmt.Errorf("refusing to follow a link outside %s", c.baseURL)
		}
		target = pathAndQuery
	}
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(withAttempt(ctx, attempt), method, target, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		release, graph := func() {}, c.graph != nil && isGraph(pathAndQuery)
		if graph {
			if release, err = c.graph.enter(ctx, c.obs.classOf(ctx)); err != nil {
				return err
			}
		}
		resp, err := c.http.Do(req)
		if err != nil {
			release()
			return remote(err)
		}
		respBody, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if graph {
			c.graph.note(resp.Header, resp.StatusCode)
		}
		release()
		if err != nil {
			return remote(err)
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt < maxRetries {
			wait := retryAfter(resp.Header.Get("Retry-After"), attempt)
			// A read that has less time than the wait answers the throttle now, instead of waiting out its limit
			if dl, ok := ctx.Deadline(); ok && time.Until(dl) < wait {
				return remote(parseError(resp.StatusCode, respBody))
			}
			if err := sleep(ctx, wait); err != nil {
				return err
			}
			continue
		}
		if resp.StatusCode >= 300 {
			return remote(parseError(resp.StatusCode, respBody))
		}
		if out == nil {
			return nil
		}
		if err := json.Unmarshal(respBody, out); err != nil {
			return fmt.Errorf("unable to decode response from %s: %w", pathAndQuery, err)
		}
		return nil
	}
}

func parseError(status int, body []byte) error {
	var armErr struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &armErr) == nil && armErr.Error.Message != "" {
		return &Error{Status: status, Code: armErr.Error.Code, Message: armErr.Error.Message}
	}
	msg := strings.TrimSpace(string(body))
	if len(msg) > 500 {
		msg = msg[:500]
	}
	return &Error{Status: status, Message: msg}
}

func retryAfter(header string, attempt int) time.Duration {
	if s, err := strconv.Atoi(header); err == nil && s > 0 && s <= 60 {
		return time.Duration(s) * time.Second
	}
	return time.Duration(1<<attempt) * time.Second
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
