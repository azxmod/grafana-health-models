//go:build record

package azurehm

// The recorder: reads the test model example-shop from Azure through the Service's own calls and writes the raw response
// bodies, anonymized, to testdata/recorded/<API version>/ (see doc.go). Read-only; run it as
//
//	go test -tags record -run TestRecord -timeout 15m ./pkg/engine/sources/azure
//
// The token is the current `az login`'s, from `az account get-access-token --resource https://management.azure.com`.
//
// The model is the one named RECORD_MODEL (default example-shop) among the models Resource Graph lists. RECORD_SIGNAL
// (entity/signal) picks the signal whose history is recorded (default catalog-api/p95-latency).

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	azalerts "github.com/azxmod/grafana-health-models/pkg/engine/azure/alerts"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// recorder is the HTTP transport that adds the token, refuses everything that isn't a read, and keeps each exchange.
type recorder struct {
	token string
	mu    sync.Mutex
	label string
	seen  map[string]bool
	count map[string]int
	raw   []rawExchange
}

type rawExchange struct {
	label, method, path string
	request, response   []byte
	status              int
}

var readOnlyPosts = regexp.MustCompile(`/(getHistory|getSignalHistory|getDataAnnotations)\?|^/providers/Microsoft\.ResourceGraph/resources\?`)

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	pathAndQuery := req.URL.RequestURI()
	switch {
	case req.Method == http.MethodGet:
	case req.Method == http.MethodPost && readOnlyPosts.MatchString(pathAndQuery):
	default:
		return nil, fmt.Errorf("recorder: refusing %s %s (read-only)", req.Method, req.URL.Path)
	}
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(body))
	}
	req.Header.Set("Authorization", "Bearer "+r.token)
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	respBody, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(respBody))
	r.mu.Lock()
	defer r.mu.Unlock()
	if key := requestKey(req.Method, pathAndQuery, body); !r.seen[key] {
		r.seen[key] = true
		r.raw = append(r.raw, rawExchange{r.label, req.Method, pathAndQuery, body, respBody, resp.StatusCode})
	}
	return resp, nil
}

func (r *recorder) setLabel(l string) { r.mu.Lock(); r.label = l; r.mu.Unlock() }

// keepModel drops the Resource Graph rows of other models (the identity may see more than the test model).
func keepModel(body []byte, keep func(row map[string]any) bool) []byte {
	var resp map[string]any
	if json.Unmarshal(body, &resp) != nil {
		return body
	}
	rows, ok := resp["data"].([]any)
	if !ok {
		return body
	}
	kept := []any{}
	for _, row := range rows {
		if m, ok := row.(map[string]any); ok && keep(m) {
			kept = append(kept, row)
		}
	}
	resp["data"], resp["count"], resp["totalRecords"] = kept, len(kept), len(kept)
	out, _ := json.Marshal(resp)
	return out
}

func TestRecord(t *testing.T) {
	out, err := exec.Command("az", "account", "get-access-token", "--resource", "https://management.azure.com", "-o", "json").Output()
	if err != nil {
		t.Fatalf("az account get-access-token (run az login, in the tenant of the test model): %v", err)
	}
	var tok struct {
		AccessToken string `json:"accessToken"`
	}
	if err := json.Unmarshal(out, &tok); err != nil || tok.AccessToken == "" {
		t.Fatal("no accessToken in the output of az account get-access-token")
	}
	modelName := os.Getenv("RECORD_MODEL")
	if modelName == "" {
		modelName = "example-shop"
	}

	rec := &recorder{token: tok.AccessToken, seen: map[string]bool{}, count: map[string]int{}}
	svc := NewService(azure.NewTestClient("https://management.azure.com", &http.Client{Transport: rec}))
	now := time.Now().UTC().Truncate(time.Minute)
	svc.now = func() time.Time { return now }
	// 721 points per 12 h window of a 1-minute signal: 3 pages.
	svc.PageSize = 300
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	month := now.Add(-30 * 24 * time.Hour)

	rec.setLabel("models")
	models, err := svc.Models(ctx)
	must(err)
	var model healthmodels.Model
	for _, m := range models {
		if m.Name == modelName {
			model = m
		}
	}
	if model.ID == "" {
		t.Fatalf("model %q not among the %d models", modelName, len(models))
	}
	isOurs := func(row map[string]any) bool {
		return strings.Contains(strings.ToLower(fmt.Sprint(row["id"], row["modelId"])), "/healthmodels/"+strings.ToLower(modelName))
	}

	rec.setLabel("model")
	var rawModel json.RawMessage
	must(svc.client.Do(ctx, http.MethodGet, model.ID+"?api-version="+APIVersion, nil, &rawModel))
	rec.setLabel("entities")
	entities, err := svc.Entities(ctx, model.ID)
	must(err)
	rec.setLabel("relationships")
	_, err = svc.Relationships(ctx, model.ID)
	must(err)
	t.Logf("%d entities", len(entities))

	// Entities one by one and their signal definitions: every entity's, so each kind of signal is covered.
	var historyEntity, historySignal, resourceID string
	for i := range entities {
		e := entities[i]
		rec.setLabel("entity-" + e.Name)
		_, err := svc.Entity(ctx, model.ID, e.Name)
		must(err)
		rec.setLabel("signal-definition")
		must(svc.WithDefinitions(ctx, model.ID, &e))
		for _, s := range e.Properties.SignalGroups.AllSignals() {
			t.Logf("entity %s signal %s kind %s definition %s", e.Name, s.Name, s.SignalKind, s.SignalDefinitionName)
		}
		if g := e.Properties.SignalGroups.AzureResource; g != nil && resourceID == "" && resourceIDPattern.MatchString(g.AzureResourceID) && !strings.Contains(g.AzureResourceID, "healthmodels") {
			resourceID = g.AzureResourceID
		}
	}
	// A nested model's graph, as the graph reads it.
	for _, e := range entities {
		if nested, _ := svc.NestedModel(e); nested != "" && strings.Contains(strings.ToLower(nested), "/healthmodels/"+strings.ToLower(modelName)) {
			rec.setLabel("nested-entities")
			_, err := svc.Entities(ctx, nested)
			must(err)
			rec.setLabel("nested-relationships")
			_, err = svc.Relationships(ctx, nested)
			must(err)
		}
	}
	// The model's signal definitions, each read the way WithDefinitions reads one.
	rec.setLabel("signal-definitions")
	definitions, err := listAll[struct {
		Name string `json:"name"`
	}](ctx, svc, model.ID+"/signaldefinitions?api-version="+APIVersion)
	must(err)
	t.Logf("%d signal definitions", len(definitions))
	for _, d := range definitions {
		rec.setLabel("signal-definition")
		ref, err := parseModelID(model.ID)
		must(err)
		_, err = svc.signalDefinition(ctx, ref, d.Name)
		must(err)
	}
	signal := os.Getenv("RECORD_SIGNAL")
	if signal == "" {
		signal = "catalog-api/p95-latency" // a Prometheus signal with a value every minute
	}
	historyEntity, historySignal, _ = strings.Cut(signal, "/")

	for i, e := range entities {
		if i >= 4 {
			break
		}
		rec.setLabel("entity-history-" + e.Name)
		_, _, _, err := svc.EntityHistory(ctx, model.ID, e.Name, month, now)
		must(err)
	}
	rec.setLabel("signal-history-" + historyEntity + "-" + historySignal)
	points, stats, err := svc.SignalHistory(ctx, model.ID, historyEntity, historySignal, now.Add(-14*time.Hour), now)
	must(err)
	t.Logf("signal history %s/%s: %d points, %+v", historyEntity, historySignal, len(points), stats)

	rec.setLabel("annotations")
	_, err = svc.Annotations(ctx, model.ID, "", month, now)
	must(err)

	rec.setLabel("alerts")
	found, err := svc.Alerts(ctx, model.ID, "", month, now)
	must(err)
	rec.setLabel("fired-alerts")
	_, err = svc.FiredAlerts(ctx, month)
	must(err)
	if len(found) > 0 {
		rec.setLabel("alert")
		_, err = svc.AlertByID(ctx, found[0].ID)
		must(err)
	} else {
		t.Log("no alert in the last 30 days: the alert GET isn't recorded")
	}
	if resourceID != "" {
		rec.setLabel("resource-health")
		_, err = svc.ResourceHealthEvents(ctx, resourceID, month, now)
		must(err)
		rec.setLabel("resource-tenants")
		_, err = svc.ResourceTenants(ctx, []string{resourceID})
		must(err)
	}

	// Write: anonymize, name, indent.
	a := newAnonymizer()
	m := manifest{APIVersion: APIVersion, ResourceHealthAPIVersion: resourceHealthAPIVersion, AlertsAPIVersion: azalerts.APIVersion,
		ResourceGraphAPIVersion: "2022-10-01", RecordedOn: now.Format("2006-01-02"), Now: now, PageSize: svc.PageSize, Model: a.text(model.ID)}
	dir := recordedDir(APIVersion)
	must(os.RemoveAll(dir))
	must(os.MkdirAll(dir, 0o755))
	for _, x := range rec.raw {
		body := x.response
		if strings.HasPrefix(x.path, "/providers/Microsoft.ResourceGraph/") {
			body = keepModel(body, isOurs)
		}
		label := fileLabel(x.label, x.path)
		rec.count[label]++
		name := fmt.Sprintf("%s-%02d", slug(a.text(label)), rec.count[label])
		it := interaction{Name: name, Method: x.method, Path: a.text(x.path), Status: x.status}
		if len(x.request) > 0 {
			it.Request = json.RawMessage(a.text(string(x.request)))
		}
		text := a.text(string(body))
		var indented bytes.Buffer
		if json.Indent(&indented, []byte(text), "", "  ") != nil {
			indented.Reset()
			indented.WriteString(text)
		}
		indented.WriteByte('\n')
		must(os.WriteFile(filepath.Join(dir, name+".json"), indented.Bytes(), 0o644))
		m.Interactions = append(m.Interactions, it)
	}
	out, err = json.MarshalIndent(m, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(dir, "manifest.json"), append(out, '\n'), 0o644))
	t.Logf("wrote %d recordings to %s", len(m.Interactions), dir)
}

// fileLabel adds what a call is about to its label where one label covers several calls: the entity of a data
// annotations call, the signal definition of a definition read. Files are <operation>[-<entity>[-<signal>]]-<NN>.
func fileLabel(label, path string) string {
	if m := annotationsPath.FindStringSubmatch(path); m != nil {
		return label + "-" + m[1]
	}
	if m := definitionPath.FindStringSubmatch(path); m != nil && label == "signal-definition" {
		return label + "-" + m[1]
	}
	return label
}

var (
	annotationsPath = regexp.MustCompile(`/entities/([^/]+)/getDataAnnotations\?`)
	definitionPath  = regexp.MustCompile(`/signaldefinitions/([^/?]+)\?`)
)

func slug(s string) string {
	return strings.Trim(regexp.MustCompile(`[^a-zA-Z0-9-]+`).ReplaceAllString(s, "-"), "-")
}
