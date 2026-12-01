package azurehm

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// PromQL signals are charted by a Grafana Prometheus datasource on the signal's Azure Monitor workspace, run by the
// browser as the viewer (like a custom model's signal); that datasource has its own Azure sign-in. The source finds
// the datasource: the fixed one the datasource's setting names for the workspace, else the one whose address is the
// workspace's Prometheus query endpoint (read from the workspace, Microsoft.Monitor/accounts).

var _ healthmodels.PrometheusUser = (*Service)(nil)

const (
	workspaceAPIVersion = "2023-04-03"
	endpointTTL         = 10 * time.Minute
	endpointFailedTTL   = time.Minute
	// noPromNote is what a PromQL signal's chart says while no datasource is found.
	noPromNote = "no Prometheus datasource for this workspace: add one in Connections with the workspace's query endpoint"
)

// SetPrometheus is where the Grafana Prometheus datasources are read from, and the workspaces' fixed datasources.
func (s *Service) SetPrometheus(list healthmodels.PrometheusDatasources, fixed map[string]string) {
	s.promList = list
	s.promFixed = map[string]string{}
	for k, v := range fixed {
		s.promFixed[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
}

type endpointEntry struct {
	endpoint string
	err      error
}

// endpointTTLOf is how long a workspace's answer is kept: a failure shorter, so a workspace that could not be read is asked again soon.
func endpointTTLOf(e endpointEntry) time.Duration {
	if e.err != nil {
		return endpointFailedTTL
	}
	return endpointTTL
}

// queryEndpoint is the workspace's Prometheus query endpoint (an address), cached.
func (s *Service) queryEndpoint(ctx context.Context, workspaceID string) (string, error) {
	key := strings.ToLower(workspaceID)
	if e, ok := s.endpoints.get(key, s.now()); ok {
		return e.endpoint, e.err
	}
	// Viewers asking at once share one read
	v, _, _ := s.flights.Do("endpoint:"+key, func() (any, error) {
		var acct struct {
			Properties struct {
				Metrics struct {
					PrometheusQueryEndpoint string `json:"prometheusQueryEndpoint"`
				} `json:"metrics"`
			} `json:"properties"`
		}
		err := s.client.Do(ctx, http.MethodGet, workspaceID+"?api-version="+workspaceAPIVersion, nil, &acct)
		if ctx.Err() != nil {
			return endpointEntry{err: ctx.Err()}, nil
		}
		e := endpointEntry{endpoint: acct.Properties.Metrics.PrometheusQueryEndpoint, err: err}
		s.endpoints.put(key, e, s.now(), endpointTTLOf(e))
		return e, nil
	})
	e := v.(endpointEntry)
	return e.endpoint, e.err
}

// sameAddress says whether two addresses are the same service: the same host, whatever the scheme, path or case.
func sameAddress(a, b string) bool {
	host := func(v string) string {
		v = strings.TrimSpace(v)
		if !strings.Contains(v, "://") {
			v = "https://" + v
		}
		u, err := url.Parse(v)
		if err != nil {
			return ""
		}
		return strings.ToLower(u.Hostname())
	}
	ha := host(a)
	return ha != "" && ha == host(b)
}

// promDatasource is the UID of the Prometheus datasource for the workspace: "" and the reason when there is none.
func (s *Service) promDatasource(ctx context.Context, workspaceID string) (uid, note string) {
	if uid := s.promFixed[strings.ToLower(workspaceID)]; uid != "" {
		return uid, ""
	}
	if s.promList == nil {
		return "", noPromNote
	}
	// The reasons can carry what a viewer must not read (the workspace's resource names, Grafana's internal address):
	// the detail goes to the log, the viewer gets a fixed sentence
	list, err := s.promList.PrometheusDatasources(ctx)
	if err != nil {
		slog.Warn("The Prometheus datasources can't be read", "error", err)
		return "", "the Prometheus datasources can't be read (details in Grafana's log)"
	}
	endpoint, err := s.queryEndpoint(ctx, workspaceID)
	if err != nil {
		slog.Warn("The workspace's query endpoint can't be read", "workspace", workspaceID, "error", err)
		return "", "the workspace's query endpoint can't be read (details in Grafana's log)"
	}
	// Several datasources on the workspace: the first by name wins (prometheusDatasources chooses another)
	list = slices.Clone(list)
	slices.SortFunc(list, func(a, b healthmodels.QueryDatasource) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.UID, b.UID))
	})
	for _, d := range list {
		if sameAddress(d.URL, endpoint) {
			return d.UID, ""
		}
	}
	return "", noPromNote
}

// promDataQuery is a PromQL signal's chart: its query on the Prometheus datasource, with the recorded values next to
// the line; without a datasource, the recorded values alone and the reason as a notice.
func (s *Service) promDataQuery(ctx context.Context, q SignalQuery) healthmodels.SignalDataQuery {
	uid, note := s.promDatasource(ctx, q.WorkspaceID)
	if uid == "" {
		return healthmodels.SignalDataQuery{Reads: true, Info: note}
	}
	query, _ := json.Marshal(map[string]any{"expr": q.Query, "range": true, "instant": false})
	return healthmodels.SignalDataQuery{Datasource: &healthmodels.DatasourceRef{Type: "prometheus", UID: uid},
		Query: query, Recorded: true}
}
