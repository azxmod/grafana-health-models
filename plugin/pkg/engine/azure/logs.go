package azure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// The Log Analytics query API is a different service from Resource Manager: its own endpoint and token audience
// (https://api.loganalytics.io, the cloud's logAnalytics setting). The query is a POST that only reads. Learn:
// https://learn.microsoft.com/azure/azure-monitor/logs/api/azure-resource-queries (a workspace is queried by its
// resource ID, so a signal's workspace needs no lookup of its GUID).

// logsResourceID accepts a workspace resource ID and nothing that could reach another path.
var logsResourceID = regexp.MustCompile(`(?i)^/subscriptions/[0-9A-Za-z-]+/resourceGroups/[A-Za-z0-9_.()-]+/providers/Microsoft\.OperationalInsights/workspaces/[A-Za-z0-9-]+$`)

// ErrNoLogs: this client has no sign-in for Log Analytics.
var ErrNoLogs = errors.New("the datasource's sign-in can't get a Log Analytics token")

// HasLogs says whether the client can query Log Analytics.
func (c *Client) HasLogs() bool { return c.logs != nil }

// LogsTable is the primary table of a Log Analytics query's result.
type LogsTable struct {
	Columns []LogsColumn
	Rows    [][]json.RawMessage
}

// LogsColumn is a result column: its name and Kusto type ("datetime", "real", "long", "string", …).
type LogsColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// QueryLogs runs a read-only KQL query on a Log Analytics workspace (by resource ID) over [from, to] and returns
// the result's first table. A zero from sends no timespan: the query's own time range applies.
func (c *Client) QueryLogs(ctx context.Context, workspaceID, query string, from, to time.Time) (LogsTable, error) {
	if c.logs == nil {
		return LogsTable{}, remote(ErrNoLogs)
	}
	if !logsResourceID.MatchString(workspaceID) {
		return LogsTable{}, fmt.Errorf("%q is not a Log Analytics workspace resource ID", workspaceID)
	}
	reqBody := map[string]string{"query": query}
	if !from.IsZero() {
		reqBody["timespan"] = from.UTC().Format(time.RFC3339) + "/" + to.UTC().Format(time.RFC3339)
	}
	payload, _ := json.Marshal(reqBody)
	var body []byte
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.logsBase+"/v1"+workspaceID+"/query", bytes.NewReader(payload))
		if err != nil {
			return LogsTable{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		start := time.Now()
		resp, err := c.logs.Do(req)
		if err != nil {
			c.countLogs(start, true)
			return LogsTable{}, remote(err)
		}
		body, err = io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		c.countLogs(start, err != nil || resp.StatusCode >= 300)
		if err != nil {
			return LogsTable{}, remote(err)
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt < maxRetries {
			if err := sleep(ctx, retryAfter(resp.Header.Get("Retry-After"), attempt)); err != nil {
				return LogsTable{}, err
			}
			continue
		}
		if resp.StatusCode >= 300 {
			return LogsTable{}, remote(parseError(resp.StatusCode, body))
		}
		break
	}
	var res struct {
		Tables []struct {
			Name    string              `json:"name"`
			Columns []LogsColumn        `json:"columns"`
			Rows    [][]json.RawMessage `json:"rows"`
		} `json:"tables"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return LogsTable{}, fmt.Errorf("unable to decode the Log Analytics response: %w", err)
	}
	for _, t := range res.Tables {
		if strings.EqualFold(t.Name, "PrimaryResult") {
			return LogsTable{Columns: t.Columns, Rows: t.Rows}, nil
		}
	}
	return LogsTable{}, errors.New("the Log Analytics response has no PrimaryResult table")
}

// countLogs adds a Log Analytics request to the read counts (ReadStats); its client has no observer, so the request
// is counted here and goes through no breaker or place.
func (c *Client) countLogs(start time.Time, failed bool) {
	if c.obs == nil {
		return
	}
	took := time.Since(start)
	c.obs.count("Log Analytics query", took >= slowRead, failed, !failed && took >= overRead, took)
}
