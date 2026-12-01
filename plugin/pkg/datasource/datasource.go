package datasource

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"

	"github.com/azxmod/grafana-health-models/pkg/datasource/alerts"
	"github.com/azxmod/grafana-health-models/pkg/datasource/appdata"
	"github.com/azxmod/grafana-health-models/pkg/datasource/azureauth"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/graph"
	"github.com/azxmod/grafana-health-models/pkg/datasource/history"
	"github.com/azxmod/grafana-health-models/pkg/datasource/record"
	"github.com/azxmod/grafana-health-models/pkg/datasource/signalchart"
	"github.com/azxmod/grafana-health-models/pkg/datasource/status"
	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/references"
	azurehm "github.com/azxmod/grafana-health-models/pkg/engine/sources/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

var (
	_ backend.QueryDataHandler      = (*Datasource)(nil)
	_ backend.CheckHealthHandler    = (*Datasource)(nil)
	_ instancemgmt.InstanceDisposer = (*Datasource)(nil)
)

// NewDatasource creates a datasource instance for one set of datasource settings.
func NewDatasource(ctx context.Context, settings backend.DataSourceInstanceSettings) (instancemgmt.Instance, error) {
	appHTTP := &http.Client{Timeout: 10 * time.Second}
	env := &core.Env{AppHTTP: appHTTP, References: &references.Cache{}}
	var settingsJSON struct {
		AzureMonitor string `json:"azureMonitorDatasource"`
		// PrometheusDatasources maps an Azure Monitor workspace's resource ID to the UID of its Prometheus datasource
		PrometheusDatasources map[string]string `json:"prometheusDatasources"`
		GrafanaURL            string            `json:"grafanaUrl"`
	}
	_ = json.Unmarshal(settings.JSONData, &settingsJSON)
	env.AzureMonitor = strings.TrimSpace(settingsJSON.AzureMonitor)
	env.Grafana = appdata.NewEndpoint(settingsJSON.GrafanaURL)
	env.App = &appdata.SettingsReader{HTTP: appHTTP, Grafana: env.Grafana}
	env.Routes = &appdata.Routes{HTTP: appHTTP, Grafana: env.Grafana, Datasource: settings.UID}
	env.Maintenance = &appdata.MaintenanceReader{HTTP: &http.Client{Timeout: 10 * time.Second}, Grafana: env.Grafana}
	var settingErrs []error
	if env.Grafana.Err != nil {
		settingErrs = append(settingErrs, env.Grafana.Err)
	}
	var authType string
	client, err := azureauth.NewClient(ctx, settings)
	if err != nil {
		// Keep the instance: Azure's reads and the connection test (Save & test) answer with the configuration
		// problem, and custom models still work.
		env.Sources = append(env.Sources, azurehm.Unavailable(err))
	} else {
		env.Sources, authType = append(env.Sources, azurehm.NewService(client)), client.AuthType
	}
	// What Azure keeps (the history) and what it is read for (the models, entities and states) is copied into the app's
	// database by its poll and read from there
	for _, src := range env.Sources {
		if u, ok := src.(healthmodels.RecordedHistoryUser); ok {
			u.SetRecordedHistory(&appdata.RecordedHistory{HTTP: appHTTP, Grafana: env.Grafana})
		}
		// The app's poll reads every datasource of the type and stores its models and the models it owns; this
		// datasource answers from its own list's snapshot
		if u, ok := src.(healthmodels.PrometheusUser); ok {
			u.SetPrometheus(&appdata.PrometheusSources{HTTP: appHTTP, Grafana: env.Grafana}, settingsJSON.PrometheusDatasources)
		}
		if u, ok := src.(healthmodels.SnapshotUser); ok {
			u.SetSnapshots(&appdata.Snapshots{HTTP: appHTTP, Grafana: env.Grafana, Datasource: settings.UID})
		}
		// What a source returned for a time that has settled is kept in the app's database and not asked for again
		if u, ok := src.(healthmodels.SettledUser); ok {
			u.SetSettled(&appdata.Settled{HTTP: appHTTP, Grafana: env.Grafana})
		}
	}
	{
		// The folder's models and the ones made through the API, which the app keeps in its database and serves
		src := custom.New(custom.Dir())
		src.SetStored(&appdata.CustomDefinitions{HTTP: &http.Client{Timeout: 5 * time.Second}, Grafana: env.Grafana})
		// The app evaluates them (pkg/app, custom.go)
		evals := &appdata.CustomEvaluations{HTTP: &http.Client{Timeout: 15 * time.Second}, Grafana: env.Grafana}
		src.SetEvaluations(evals)
		src.SetAnnotationReader(evals)
		src.SetRemote(remote{func() healthmodels.Sources { return env.Sources }})
		env.Sources = append(env.Sources, src)
	}
	d := newDatasource(env, core.NewNotReadyTracker(core.CheckIntervalOf(settings.JSONData)))
	d.authType, d.settingErrs = authType, settingErrs
	return d, nil
}

// Datasource serves health model queries: each query type goes to the view that answers it.
type Datasource struct {
	*core.Env
	authType string
	// settingErrs are the datasource's settings that were refused (Save & test says so)
	settingErrs []error
	alerts      *alerts.Views
	signalchart *signalchart.Views
	handlers    map[string]core.Handler
}

// newDatasource is the datasource over env with every view; ready is the alerts' grace period (nil: the shortest).
func newDatasource(env *core.Env, ready *core.NotReadyTracker) *Datasource {
	d := &Datasource{Env: env, alerts: alerts.New(env, ready), signalchart: signalchart.New(env), handlers: map[string]core.Handler{}}
	for _, hs := range []map[string]core.Handler{graph.New(env).Handlers(), history.New(env).Handlers(),
		d.signalchart.Handlers(), record.New(env).Handlers(), d.alerts.Handlers(), status.New(env).Handlers()} {
		maps.Copy(d.handlers, hs)
	}
	return d
}

func (d *Datasource) Dispose() {}

func (d *Datasource) QueryData(ctx context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	response := backend.NewQueryDataResponse()
	for _, q := range req.Queries {
		response.Responses[q.RefID] = d.query(ctx, q)
	}
	return response, nil
}

func (d *Datasource) query(ctx context.Context, dq backend.DataQuery) backend.DataResponse {
	q, err := core.ParseQuery(dq.JSON)
	if err != nil {
		return backend.ErrDataResponse(backend.StatusBadRequest, err.Error())
	}
	if q, err = d.ResolvePaths(ctx, q); err != nil {
		return backend.ErrDataResponse(backend.StatusBadRequest, err.Error())
	}
	h, ok := d.handlers[q.QueryType]
	if !ok {
		return backend.ErrDataResponse(backend.StatusBadRequest, fmt.Sprintf("unknown query type %q", q.QueryType))
	}
	// A blank model, entity or signal (e.g. a variable with no options) means "nothing to show", not an error.
	if (q.NeedsModel() && q.ModelID == "") || (q.NeedsEntity() && q.Entity == "") ||
		(q.QueryType == core.QueryTypeSignalHistory && q.Signal == "") {
		return backend.DataResponse{}
	}
	// Reads that answered with an older list of alerts say so on the frames they made, as an age for the panels that show it (the alerts view also says it in its notices)
	ctx, stale := healthmodels.WithStaleNotes(ctx)
	if bool(q.Fresh) && q.QueryType == core.QueryTypeGraph && fromApp(ctx) {
		ctx = healthmodels.AsFresh(ctx)
	}
	frames, err := h(ctx, q, dq)
	if err != nil {
		// Azure's failures (an error answer, a throttle, a timeout) are downstream: Grafana doesn't count them against the plugin
		if azure.IsRemote(err) {
			return backend.ErrorResponseWithErrorSource(backend.DownstreamError(err))
		}
		return backend.ErrDataResponse(backend.StatusBadRequest, err.Error())
	}
	core.NoteAge(frames, stale())
	return backend.DataResponse{Frames: frames}
}

// CheckHealth (Save & test) tests the sources that have a connection test (Azure: its status), then says for every
// other source (custom models) how many models it loaded, how many definitions are invalid, or why it can't list
// them. It fails when the connection test fails, or when there's none and no source could list its models.
func (d *Datasource) CheckHealth(ctx context.Context, _ *backend.CheckHealthRequest) (*backend.CheckHealthResult, error) {
	status, working := backend.HealthStatusOk, false
	var lines []string
	for _, err := range d.settingErrs {
		status = backend.HealthStatusError
		lines = append(lines, err.Error()+".")
	}
	n, err := d.Opt().CheckAccess(ctx)
	switch {
	case err == nil:
		working = true
		lines = append(lines, fmt.Sprintf("Connected to Azure Resource Manager (%s); %d subscription(s) visible.", d.authType, n))
	case !core.IsNotSupported(err):
		status = backend.HealthStatusError
		lines = append(lines, err.Error())
	}
	for _, src := range d.Sources {
		if _, tested := src.(healthmodels.AccessChecker); tested {
			continue
		}
		name := healthmodels.SourceName(src)
		list, err := src.Models(ctx)
		if err != nil {
			lines = append(lines, name+": "+err.Error()+".")
			continue
		}
		// Custom models without a folder and without a model made through the API are not worth a line
		if cs, ok := src.(*custom.Source); ok && !cs.HasFolder() && len(list) == 0 && len(cs.InvalidDefinitions(ctx)) == 0 {
			continue
		}
		working = true
		line := fmt.Sprintf("%s: %d loaded", name, len(list))
		if c, ok := src.(healthmodels.DefinitionChecker); ok {
			if inv := len(c.InvalidDefinitions(ctx)); inv > 0 {
				line += fmt.Sprintf(", %d invalid (the plugin's Configuration page lists their errors)", inv)
			}
		}
		lines = append(lines, line+".")
	}
	if !working {
		status = backend.HealthStatusError
	}
	if len(lines) == 0 {
		lines = []string{"No health model source is configured."}
	}
	return &backend.CheckHealthResult{Status: status, Message: strings.Join(lines, " ")}, nil
}
