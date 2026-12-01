package customeval

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/evaluator"
	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom/format"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// The custom models' evaluator runs here, in the app (docs/contributing/design/custom-health-models.md): the app's service account may query
// datasources and write annotations, the nested datasource's may not. The datasource's custom source reads the
// states and the history from the evaluator through the resources below (pkg/datasource/appdata/customeval.go).

// maxIntervalEnv is the ini key custom_max_interval of the app's section: caps the custom models' signal intervals
// for local development and tests (evaluator.Evaluator.SetMaxInterval).
const maxIntervalEnv = "GF_PLUGIN_CUSTOM_MAX_INTERVAL"

// New is the evaluator over the custom models of src, the folder's and the ones made through the API (for the
// resources; the app runs it once the instance holds the state, so one instance evaluates), nil without the app's
// Grafana access.
func New(src *custom.Source, client *grafana.Client, jsonData []byte, database func() (*db.DB, error)) *evaluator.Evaluator {
	if src == nil || client == nil {
		return nil
	}
	ev := evaluator.NewEvaluator(src, func(ctx context.Context, ds healthmodels.DatasourceRef,
		query json.RawMessage, from, to time.Time) ([]float64, error) {
		return queryDatasource(ctx, client, ds, query, from, to)
	}, dbStore{database})
	var cfg struct {
		Interval string `json:"customDefaultInterval"`
	}
	_ = json.Unmarshal(jsonData, &cfg)
	every, err := format.ParseDefaultInterval(cfg.Interval)
	if err != nil {
		log.DefaultLogger.Warn("Custom health models: the Evaluate signals every setting is ignored", "error", err)
	}
	ev.SetDefaultInterval(every)
	// Local development and tests only: every signal at least this often (stack/grafana/grafana.ini)
	if v := os.Getenv(maxIntervalEnv); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			ev.SetMaxInterval(d)
			log.DefaultLogger.Warn("Custom health models: every signal runs at least this often (custom_max_interval, for development)", "max", d)
		} else {
			log.DefaultLogger.Warn("Custom health models: custom_max_interval is ignored, not a duration such as 10s", "value", v)
		}
	}
	log.DefaultLogger.Info("Custom health models: evaluating once this instance holds the state", "dir", custom.Dir(), "interval", every)
	return ev
}

// queryDatasource runs one query through Grafana's query API as the app's service account and returns the values
// of the first numeric field of the first frame.
func queryDatasource(ctx context.Context, c *grafana.Client, ds healthmodels.DatasourceRef, query json.RawMessage, from, to time.Time) ([]float64, error) {
	q := map[string]any{}
	if len(query) > 0 {
		if err := json.Unmarshal(query, &q); err != nil {
			return nil, fmt.Errorf("the signal's query: %w", err)
		}
	}
	q["refId"] = "A"
	q["datasource"] = ds
	if _, ok := q["intervalMs"]; !ok {
		q["intervalMs"] = 15000
	}
	if _, ok := q["maxDataPoints"]; !ok {
		q["maxDataPoints"] = 100
	}
	body := map[string]any{"queries": []any{q}, "from": strconv.FormatInt(from.UnixMilli(), 10), "to": strconv.FormatInt(to.UnixMilli(), 10)}
	var res struct {
		Results map[string]struct {
			Error  string `json:"error"`
			Frames []struct {
				Schema struct {
					Fields []struct {
						Type string `json:"type"`
					} `json:"fields"`
				} `json:"schema"`
				Data struct {
					Values [][]json.RawMessage `json:"values"`
				} `json:"data"`
			} `json:"frames"`
		} `json:"results"`
	}
	if err := c.Do(ctx, http.MethodPost, "/api/ds/query", body, &res); err != nil {
		if errors.Is(err, grafana.ErrNotFound) {
			return nil, fmt.Errorf("datasource %q not found", ds.UID)
		}
		return nil, err
	}
	r := res.Results["A"]
	if r.Error != "" {
		return nil, errors.New(r.Error)
	}
	for _, f := range r.Frames {
		for i, field := range f.Schema.Fields {
			if field.Type != "number" || i >= len(f.Data.Values) {
				continue
			}
			var out []float64
			for _, raw := range f.Data.Values[i] {
				var v *float64
				if err := json.Unmarshal(raw, &v); err != nil {
					return nil, fmt.Errorf("a value of the query's result isn't a number: %s", raw)
				}
				if v != nil {
					out = append(out, *v)
				}
			}
			return out, nil
		}
	}
	return nil, nil
}

// Register adds the evaluator's reads for the datasource: GET /custom/states?model=<name>, and
// GET /custom/history?model&entity[&signal]&from&to (RFC 3339). Anyone who can use the app can read them, as the
// states are on every dashboard.
func Register(mux *http.ServeMux, ev *evaluator.Evaluator) {
	// GET /custom/status is the Configuration page's read-only view: the folder, the models and files, the last
	// evaluation. Without a folder (or the app's Grafana access) the answer has no dir and no models.
	// Org Admins only: it shows server paths, and only the Admin Configuration page reads it.
	mux.HandleFunc("GET /custom/status", func(w http.ResponseWriter, r *http.Request) {
		if u := backend.UserFromContext(r.Context()); !access.IsAdmin(u) {
			http.Error(w, "only org Admins can read the custom models' status", http.StatusForbidden)
			return
		}
		if ev == nil {
			reply.SendJSON(w, http.StatusOK, evaluator.Status{Dir: custom.Dir(), Models: []evaluator.ModelState{}, Invalid: []healthmodels.InvalidDefinition{}})
			return
		}
		reply.SendJSON(w, http.StatusOK, ev.Status(r.Context()))
	})
	mux.HandleFunc("GET /custom/states", func(w http.ResponseWriter, r *http.Request) {
		if ev == nil {
			http.Error(w, "no custom models are evaluated (the app has no Grafana access: no service account)", http.StatusServiceUnavailable)
			return
		}
		st, err := ev.States(r.Context(), r.URL.Query().Get("model"))
		writeJSON(w, st, err)
	})
	mux.HandleFunc("GET /custom/history", func(w http.ResponseWriter, r *http.Request) {
		if ev == nil {
			http.Error(w, "no custom models are evaluated (the app has no Grafana access: no service account)", http.StatusServiceUnavailable)
			return
		}
		q := r.URL.Query()
		from, err1 := time.Parse(time.RFC3339Nano, q.Get("from"))
		to, err2 := time.Parse(time.RFC3339Nano, q.Get("to"))
		if err1 != nil || err2 != nil || q.Get("model") == "" || q.Get("entity") == "" {
			http.Error(w, "model, entity, from and to (RFC 3339) are required", http.StatusBadRequest)
			return
		}
		if sig := q.Get("signal"); sig != "" {
			pts, err := ev.SignalHistory(r.Context(), q.Get("model"), q.Get("entity"), sig, from, to)
			writeJSON(w, custom.SignalHistoryReply{Points: pts}, err)
			return
		}
		start, tr, end, err := ev.EntityHistory(r.Context(), q.Get("model"), q.Get("entity"), from, to)
		writeJSON(w, custom.EntityHistoryReply{Start: start, Transitions: tr, End: end}, err)
	})
}

// writeJSON answers 409 for a model not evaluated yet (custom.ErrNotReady), which the datasource tells from a failure.
func writeJSON(w http.ResponseWriter, v any, err error) {
	if errors.Is(err, custom.ErrNotReady) {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	reply.WriteJSON(w, v, err)
}

// RegisterAnnotations is GET /custom/annotations?model&entity&from&to (RFC 3339; entity optional): the
// Grafana annotations tagged with the model (and the entity), as the app's service account reads them
// (custom.AnnotationReader; the datasource's account may not). Anyone who can use the app can read them.
func RegisterAnnotations(mux *http.ServeMux, c *grafana.Client) {
	mux.HandleFunc("GET /custom/annotations", func(w http.ResponseWriter, r *http.Request) {
		if c == nil {
			http.Error(w, "the app has no Grafana access (service account)", http.StatusServiceUnavailable)
			return
		}
		q := r.URL.Query()
		from, err1 := time.Parse(time.RFC3339Nano, q.Get("from"))
		to, err2 := time.Parse(time.RFC3339Nano, q.Get("to"))
		if err1 != nil || err2 != nil || q.Get("model") == "" {
			http.Error(w, "model, from and to (RFC 3339) are required", http.StatusBadRequest)
			return
		}
		list, err := grafanaAnnotations(r.Context(), c, q.Get("model"), q.Get("entity"), from, to)
		writeJSON(w, list, err)
	})
}

// annotationsLimit is how many annotations one read asks Grafana for (it lists the newest first).
const annotationsLimit = 5000

// grafanaAnnotations lists the annotations with the model's tag (and the entity's), newest first as Grafana does.
func grafanaAnnotations(ctx context.Context, c *grafana.Client, model, entity string, from, to time.Time) ([]custom.GrafanaAnnotation, error) {
	tags := []string{custom.ModelTagPrefix + model}
	if entity != "" {
		tags = append(tags, custom.EntityTagPrefix+entity)
	}
	q := url.Values{"tags": tags, "from": {strconv.FormatInt(max(from.UnixMilli(), 0), 10)},
		"to": {strconv.FormatInt(to.UnixMilli(), 10)}, "limit": {strconv.Itoa(annotationsLimit)}}
	list := []custom.GrafanaAnnotation{}
	if err := c.Do(ctx, http.MethodGet, "/api/annotations?"+q.Encode(), nil, &list); err != nil {
		return nil, err
	}
	if len(list) >= annotationsLimit {
		// Newest first: the oldest notes of the range are the ones left out
		log.DefaultLogger.Warn("Custom model notes were cut at the limit; the oldest of the range are missing",
			"model", model, "entity", entity, "limit", annotationsLimit)
	}
	return list, nil
}
