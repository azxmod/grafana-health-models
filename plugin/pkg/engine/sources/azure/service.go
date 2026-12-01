package azurehm

import (
	"context"
	"net/http"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/azure/alerts"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// Service fetches health model history.
type Service struct {
	client *azure.Client
	// alerts reads and acknowledges Azure Monitor alerts (pkg/engine/azure/alerts).
	alerts *alerts.Client
	// sdk holds Microsoft's SDK clients (sdk.go), which make the Health Models reads.
	sdk sdkClients
	// settled keeps what Azure returned for windows that have settled (SetSettled); nil: every read asks Azure
	settled healthmodels.SettledStore
	// replays holds the replayed points of Log Analytics signal charts (signalreplay.go).
	replays replayStore
	// replaySem limits the replayed queries running at once, for every chart and viewer; flights makes a point asked
	// for twice at once one request.
	replaySem chan struct{}
	flights   singleflight.Group
	// history reads a signal's recorded values for a chart; nil: SignalHistory. Tests set it.
	history func(ctx context.Context, modelID, entity, signal string, from, to time.Time) ([]healthmodels.SignalPoint, healthmodels.Stats, error)
	// freshEntities and freshRels share the fresh reads (healthmodels.AsFresh) of a model for a few seconds (fresh.go).
	freshEntities freshCache[[]healthmodels.Entity]
	freshRels     freshCache[[]healthmodels.Relationship]
	// definitions caches signal definitions (WithDefinitions) for definitionsTTL.
	definitions ttlCache[healthmodels.SignalQuery]
	// annotations holds the notes read (annotations.go).
	annotations annotationCache
	// entityHistories holds the entity state histories read (historycache.go).
	entityHistories entityHistoryCache
	// recorded is the plugin's own record of the history (SetRecordedHistory); nil: Azure is always asked
	recorded healthmodels.RecordedHistory
	// recordedFrom is the earliest start of the record a read found (noteRecordedFrom)
	recMu        sync.Mutex
	recordedFrom time.Time
	now          func() time.Time
	// snaps reads what the poll stored (snapshot.go)
	snaps snapshots
	// tenants holds the resources' tenants read (resources.go)
	tenants ttlCache[string]
	// rhUnsupported holds the resource types Resource Health refused (resources.go)
	rhUnsupported ttlCache[struct{}]
	// tenantNames holds the tenants' display names (tenantnames.go)
	tenantNames ttlCache[map[string]string]
	// alertReads holds the alerts read (alertcache.go)
	alertReads alertCache
	// shared is the one read of every model's alerts (alertsall.go)
	shared sharedAlerts
	// readAll is the shared read's source of the alerts (nil: Resource Graph); tests set it
	readAll func(ctx context.Context, from time.Time) ([]healthmodels.Alert, bool, error)
	// listed is the models alerts are matched to (nil: Models); tests set it
	listed func(ctx context.Context) ([]healthmodels.Model, error)

	// promList and promFixed find the Prometheus datasource of a PromQL signal's workspace (signalprom.go); endpoints
	// caches the workspaces' query endpoints
	promList  healthmodels.PrometheusDatasources
	promFixed map[string]string
	endpoints ttlCache[endpointEntry]

	// Window is the size of the aligned time windows fetched in parallel. At one point per
	// minute a 12h window (720 points) fits in a single page.
	Window      time.Duration
	Concurrency int
	// PageSize is the top of a history page (default and API maximum 1000). The recorder lowers it to get more
	// than one page out of a short window.
	PageSize int
	// A window is kept in the settled store only once it ended at least Settle ago, so late points are not lost.
	Settle time.Duration
}

func NewService(client *azure.Client) *Service {
	client.SetClassifier(healthmodels.IsRuleRead, healthmodels.IsBackgroundRead)
	return &Service{
		client:      client,
		alerts:      alerts.New(client),
		replaySem:   make(chan struct{}, replayConcurrency),
		tenants:     ttlCache[string]{max: tenantsMax},
		now:         time.Now,
		Window:      12 * time.Hour,
		Concurrency: 6,
		PageSize:    maxPageSize,
		Settle:      10 * time.Minute,
	}
}

// sourceName is the source's name in the settled store's keys.
const sourceName = "azure"

// SetSettled is where the settled reads are kept (the app's store, through the datasource).
func (s *Service) SetSettled(st healthmodels.SettledStore) { s.settled = st }

// CheckAccess lists visible subscriptions to verify the credentials.
func (s *Service) CheckAccess(ctx context.Context) (int, error) {
	var resp struct {
		Value []struct{} `json:"value"`
	}
	err := s.client.Do(ctx, http.MethodGet, "/subscriptions?api-version=2022-12-01", nil, &resp)
	return len(resp.Value), err
}

// Service is a source with every optional feature.
var (
	_ healthmodels.Source                 = (*Service)(nil)
	_ healthmodels.AlertSource            = (*Service)(nil)
	_ healthmodels.Acknowledger           = (*Service)(nil)
	_ healthmodels.ResourceHealthSource   = (*Service)(nil)
	_ healthmodels.ResourceHealthCoverage = (*Service)(nil)
	_ healthmodels.TenantResolver         = (*Service)(nil)
	_ healthmodels.DefinitionResolver     = (*Service)(nil)
	_ healthmodels.AccessChecker          = (*Service)(nil)
	_ healthmodels.Nester                 = (*Service)(nil)
	_ healthmodels.ResourceTyper          = (*Service)(nil)
	_ healthmodels.HistoryCopier          = (*Service)(nil)
	_ healthmodels.RecordedHistoryUser    = (*Service)(nil)
	_ healthmodels.SnapshotUser           = (*Service)(nil)
	_ healthmodels.SettledUser            = (*Service)(nil)
	_ healthmodels.Polled                 = (*Service)(nil)
	_ healthmodels.ReadReporter           = (*Service)(nil)
	_ healthmodels.SignInReporter         = (*Service)(nil)
)

// SignInProblem is why the sign-in to Azure has failed lately, "" when it hasn't (healthmodels.SignInReporter).
func (s *Service) SignInProblem() string { return s.client.SignInProblem() }

// ReadStats are the last hour's requests to Azure by kind (healthmodels.ReadReporter).
func (s *Service) ReadStats() []healthmodels.ReadStat {
	var out []healthmodels.ReadStat
	for _, r := range s.client.ReadStats() {
		out = append(out, healthmodels.ReadStat{Kind: r.Kind, Requests: r.Requests, Slow: r.Slow, Failed: r.Failed, Over: r.Over, Slowest: r.Slowest})
	}
	return out
}
