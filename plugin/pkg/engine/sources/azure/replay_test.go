package azurehm

// Tests on recorded Azure responses (testdata/recorded/<API version>/, see doc.go): the recorded bodies go through a
// RoundTripper into the real Service, and what it returns is compared with golden files (testdata/golden/, rewrite
// them with `go test ./pkg/engine/sources/azure -update`; the diff of the golden files is what a change did). No network.

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// replay answers requests with the recorded bodies, matched by method, path, query and request body. A request
// that wasn't recorded fails the test, so a changed request (another API version, another query) shows up.
type replay struct {
	t      *testing.T
	m      manifest
	bodies map[string]recordedResponse
	mu     sync.Mutex
}

type recordedResponse struct {
	status int
	body   []byte
}

func loadManifest(t *testing.T) (manifest, string) {
	t.Helper()
	dir := recordedDir(APIVersion)
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatalf("no recordings for API version %s (%v): record them, see the package's doc.go", APIVersion, err)
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m, dir
}

func (r *replay) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
	}
	key := requestKey(req.Method, req.URL.RequestURI(), body)
	r.mu.Lock()
	rec, ok := r.bodies[key]
	r.mu.Unlock()
	if !ok {
		r.t.Errorf("no recording for %s", key)
		return &http.Response{StatusCode: http.StatusNotImplemented, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"NotRecorded"}}`)), Header: http.Header{}, Request: req}, nil
	}
	return &http.Response{StatusCode: rec.status, Body: io.NopCloser(bytes.NewReader(rec.body)), Header: http.Header{}, Request: req}, nil
}

// newReplayService is a Service on the recordings, with the recording's clock and page size.
func newReplayService(t *testing.T) (*Service, manifest) {
	t.Helper()
	m, dir := loadManifest(t)
	r := &replay{t: t, m: m, bodies: map[string]recordedResponse{}}
	for _, it := range m.Interactions {
		body, err := os.ReadFile(filepath.Join(dir, it.Name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		r.bodies[requestKey(it.Method, it.Path, it.Request)] = recordedResponse{it.Status, body}
	}
	svc := NewService(azure.NewTestClient("https://management.azure.com", &http.Client{Transport: r}))
	svc.now = func() time.Time { return m.Now }
	svc.PageSize = m.PageSize
	return svc, m
}

// recordedBody is a recorded response by name.
func recordedBody(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(recordedDir(APIVersion), name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// golden compares v, as indented JSON, with testdata/golden/<name>.json.
func golden(t *testing.T, name string, v any) {
	t.Helper()
	got, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("testdata", "golden", name+".json")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (create it with -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the golden file (git diff after -update shows how):\n%s", name, firstDifference(string(want), string(got)))
	}
}

// firstDifference shows the first differing line of two texts, with its neighbours.
func firstDifference(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		if i >= len(w) || i >= len(g) || w[i] != g[i] {
			line := func(l []string, i int) string {
				if i < len(l) {
					return l[i]
				}
				return "<end>"
			}
			return fmt.Sprintf("line %d\n  want: %s\n  got:  %s", i+1, line(w, i), line(g, i))
		}
	}
	return ""
}

// keyPaths lists the JSON key paths of a document (array elements as "[]", empty objects and arrays as leaves),
// without the null leaves: a null carries nothing a type could miss.
func keyPaths(raw []byte) map[string]bool {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		panic(err)
	}
	paths := map[string]bool{}
	var walk func(prefix string, v any)
	walk = func(prefix string, v any) {
		switch x := v.(type) {
		case map[string]any:
			if len(x) == 0 && prefix != "" {
				paths[prefix] = true
			}
			for k, c := range x {
				walk(prefix+"."+k, c)
			}
		case []any:
			if len(x) == 0 && prefix != "" {
				paths[prefix] = true
			}
			for _, c := range x {
				walk(prefix+"[]", c)
			}
		case nil:
		default:
			paths[prefix] = true
		}
	}
	walk("", v)
	return paths
}

// unparsed lists the key paths of the recorded document that the Go value decoded from it does not keep, i.e. what
// the response carries that our types ignore. A new API version's new fields show up here.
func unparsed(t *testing.T, raw []byte, decoded any) []string {
	t.Helper()
	back, err := json.Marshal(decoded)
	if err != nil {
		t.Fatal(err)
	}
	have := keyPaths(back)
	var out []string
	for p := range keyPaths(raw) {
		if !have[p] {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

var reportedAt = regexp.MustCompile(`"reportedAt":"[^"]*",`)

func modelOf(m manifest) string { return m.Model }

func TestRecordedModels(t *testing.T) {
	svc, _ := newReplayService(t)
	models, err := svc.Models(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) == 0 {
		t.Fatal("no model")
	}
	golden(t, "models", models)
}

func TestRecordedModelResource(t *testing.T) {
	svc, m := newReplayService(t)
	ref, err := parseModelID(m.Model)
	if err != nil {
		t.Fatal(err)
	}
	f, err := svc.factory(ref.subscription)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := f.NewHealthModelsClient().Get(context.Background(), ref.group, ref.name, nil)
	if err != nil {
		t.Fatal(err)
	}
	model := struct {
		Name       string
		Properties struct{ ProvisioningState string }
	}{Name: plain(resp.Name)}
	model.Properties.ProvisioningState = str(resp.Properties.ProvisioningState)
	if model.Name != "example-shop" || model.Properties.ProvisioningState != "Succeeded" {
		t.Fatalf("model = %+v", model)
	}
}

func TestRecordedEntities(t *testing.T) {
	svc, m := newReplayService(t)
	ctx := context.Background()
	entities, err := svc.Entities(ctx, modelOf(m))
	if err != nil {
		t.Fatal(err)
	}
	if len(entities) != 11 {
		t.Fatalf("%d entities, want 11", len(entities))
	}
	states := map[string]bool{"Healthy": true, "Degraded": true, "Unhealthy": true, "Unknown": true}
	var signalKinds = map[string]int{}
	for _, e := range entities {
		if !states[e.Properties.HealthState] {
			t.Errorf("%s: health state %q", e.Name, e.Properties.HealthState)
		}
		for _, s := range e.Properties.SignalGroups.AllSignals() {
			signalKinds[s.SignalKind]++
		}
		// The single read parses to the same entity as the list.
		one, err := svc.Entity(ctx, modelOf(m), e.Name)
		if err != nil {
			t.Fatal(err)
		}
		a, _ := json.Marshal(e)
		b, _ := json.Marshal(one)
		// A signal's status is read when the entity is, so the two reads differ in when it was reported.
		a, b = reportedAt.ReplaceAll(a, nil), reportedAt.ReplaceAll(b, nil)
		if string(a) != string(b) {
			t.Errorf("%s: Entity differs from the list's entity:\n%s\n%s", e.Name, a, b)
		}
	}
	// Every kind of signal example-shop has: Azure resource metric, Log Analytics, Prometheus, and the nested model's.
	for _, kind := range []string{"AzureResourceMetric", "LogAnalyticsQuery", "PrometheusMetricsQuery", "External"} {
		if signalKinds[kind] == 0 {
			t.Errorf("no %s signal among the recorded entities: %v", kind, signalKinds)
		}
	}
	golden(t, "entities", entities)
	// What Grafana alerts take from Azure: each entity's own alerts, with a severity per state
	alerting := map[string]string{}
	for _, e := range entities {
		for _, state := range []string{"Degraded", "Unhealthy"} {
			if c := healthmodels.AlertFor(e, state); c != nil {
				alerting[e.Name+" "+state] = c.Severity
			}
		}
	}
	if want := map[string]string{"checkout Degraded": "Sev2", "checkout Unhealthy": "Sev1", "search Unhealthy": "Sev2"}; !maps.Equal(alerting, want) {
		t.Errorf("entities' alerts = %v, want %v", alerting, want)
	}

	var page struct {
		Value []healthmodels.Entity `json:"value"`
	}
	raw := recordedBody(t, "entities-01")
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	golden(t, "entities-unparsed", unparsed(t, raw, page))
}

func TestRecordedRelationships(t *testing.T) {
	svc, m := newReplayService(t)
	rels, err := svc.Relationships(context.Background(), modelOf(m))
	if err != nil {
		t.Fatal(err)
	}
	if len(rels) == 0 {
		t.Fatal("no relationships")
	}
	golden(t, "relationships", rels)
	var page struct {
		Value []healthmodels.Relationship `json:"value"`
	}
	raw := recordedBody(t, "relationships-01")
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	golden(t, "relationships-unparsed", unparsed(t, raw, page))
}

func TestRecordedNestedModel(t *testing.T) {
	svc, m := newReplayService(t)
	ctx := context.Background()
	entities, err := svc.Entities(ctx, modelOf(m))
	if err != nil {
		t.Fatal(err)
	}
	var nested string
	for _, e := range entities {
		if id, entity := svc.NestedModel(e); id != "" {
			if e.Name != "payments" || entity != "" {
				t.Errorf("%s nests %s/%s", e.Name, id, entity)
			}
			nested = id
		}
	}
	if !strings.HasSuffix(nested, "/healthmodels/example-shop-payments") {
		t.Fatalf("nested model = %q", nested)
	}
	nestedEntities, err := svc.Entities(ctx, nested)
	if err != nil {
		t.Fatal(err)
	}
	rels, err := svc.Relationships(ctx, nested)
	if err != nil {
		t.Fatal(err)
	}
	// A nested model's entities carry their signals like any model's (the signals view lists them)
	for _, e := range nestedEntities {
		if e.Name != "gateway" {
			continue
		}
		var names []string
		for _, sg := range e.Properties.SignalGroups.AllSignals() {
			names = append(names, sg.Name)
		}
		if strings.Join(names, ",") != "error-rate" {
			t.Errorf("gateway signals = %v, want [error-rate]", names)
		}
	}
	golden(t, "nested-entities", nestedEntities)
	golden(t, "nested-relationships", rels)
}

// The test model's Storage account and Catalog API signals take their query from signal definitions (one of each
// kind): WithDefinitions fills it in from the recorded Signal Definitions - Get responses.
func TestRecordedSignalDefinitions(t *testing.T) {
	svc, m := newReplayService(t)
	ctx := context.Background()
	entities, err := svc.Entities(ctx, modelOf(m))
	if err != nil {
		t.Fatal(err)
	}
	type defined struct {
		Signal     string
		Kind       string
		Definition string
		Query      healthmodels.SignalQuery
	}
	var got []defined
	for i := range entities {
		e := &entities[i]
		if err := svc.WithDefinitions(ctx, modelOf(m), e); err != nil {
			t.Fatal(err)
		}
		for _, s := range e.Properties.SignalGroups.AllSignals() {
			if s.SignalDefinitionName == "" {
				continue
			}
			if s.QueryText == "" && s.MetricName == "" {
				t.Errorf("%s/%s has no query after its definition %s", e.Name, s.Name, s.SignalDefinitionName)
			}
			got = append(got, defined{e.Name + "/" + s.Name, s.SignalKind, s.SignalDefinitionName, s.SignalQuery})
		}
	}
	kinds := map[string]bool{}
	for _, d := range got {
		kinds[d.Kind] = true
	}
	for _, k := range []string{"AzureResourceMetric", "LogAnalyticsQuery", "PrometheusMetricsQuery"} {
		if !kinds[k] {
			t.Errorf("no %s signal takes its query from a definition", k)
		}
	}
	golden(t, "signal-definitions", got)
}

func TestRecordedEntityHistory(t *testing.T) {
	svc, m := newReplayService(t)
	type result struct {
		Entity      string
		StartState  string
		Transitions []healthmodels.Transition
		EndState    string
	}
	var results []result
	var withTransitions int
	for _, it := range m.Interactions {
		if !strings.HasPrefix(it.Name, "entity-history-") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(it.Name, "entity-history-"), "-01")
		start, transitions, end, err := svc.EntityHistory(context.Background(), modelOf(m), name, m.Now.Add(-Retention), m.Now)
		if err != nil {
			t.Fatal(err)
		}
		for i := 1; i < len(transitions); i++ {
			if transitions[i].OccurredAt.Before(transitions[i-1].OccurredAt) {
				t.Errorf("%s: transitions not ascending at %d", name, i)
			}
		}
		if len(transitions) > 0 {
			withTransitions++
			if end != transitions[len(transitions)-1].NewState || start == "" {
				t.Errorf("%s: start %q end %q against %+v", name, start, end, transitions)
			}
		}
		results = append(results, result{name, start, transitions, end})
	}
	if len(results) < 3 || withTransitions == 0 {
		t.Fatalf("%d histories, %d with transitions", len(results), withTransitions)
	}
	golden(t, "entity-history", results)

	var page entityHistoryResponse
	raw := recordedBody(t, "entity-history-checkout-01")
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	golden(t, "entity-history-unparsed", unparsed(t, raw, page))
}

func TestRecordedSignalHistory(t *testing.T) {
	svc, m := newReplayService(t)
	from, to := m.Now.Add(-14*time.Hour), m.Now
	points, stats, err := svc.SignalHistory(context.Background(), modelOf(m), "catalog-api", "p95-latency", from, to)
	if err != nil {
		t.Fatal(err)
	}

	// Everything recorded, over all pages of both windows, in [from, to]: nothing lost, nothing doubled.
	want := map[time.Time]bool{}
	var pageCount, windows int
	for _, it := range m.Interactions {
		if !strings.HasPrefix(it.Name, "signal-history-") {
			continue
		}
		pageCount++
		if !strings.Contains(string(it.Request), "nextMarker") {
			windows++
		}
		var page signalHistoryResponse
		if err := json.Unmarshal(recordedBody(t, it.Name), &page); err != nil {
			t.Fatal(err)
		}
		for _, p := range page.History {
			if !p.OccurredAt.Before(from) && !p.OccurredAt.After(to) {
				want[p.OccurredAt] = true
			}
		}
	}
	if windows != 2 || pageCount < 3 {
		t.Fatalf("the recording has %d windows and %d pages, want 2 windows and 3 or more pages", windows, pageCount)
	}
	if stats.Windows != windows || stats.Pages != pageCount || stats.Truncated {
		t.Errorf("stats = %+v, recorded %d windows, %d pages", stats, windows, pageCount)
	}
	if len(points) != len(want) {
		t.Errorf("%d points, the recording has %d distinct ones in range", len(points), len(want))
	}
	for i, p := range points {
		if !want[p.OccurredAt] {
			t.Errorf("point %d at %s isn't in the recording", i, p.OccurredAt)
		}
		if i > 0 && !p.OccurredAt.After(points[i-1].OccurredAt) {
			t.Fatalf("not strictly ascending at %d", i)
		}
	}
	// The points cross the 12 h window boundary.
	boundary := m.Now.Truncate(12 * time.Hour)
	var before, after int
	for _, p := range points {
		if p.OccurredAt.Before(boundary) {
			before++
		} else {
			after++
		}
	}
	if before == 0 || after == 0 {
		t.Errorf("points before the window boundary: %d, after: %d", before, after)
	}

	byState := map[string]int{}
	for _, p := range points {
		byState[p.HealthState]++
	}
	golden(t, "signal-history", map[string]any{
		"stats": stats, "points": len(points), "byState": byState,
		"first": points[:3], "last": points[len(points)-3:],
	})

	var page signalHistoryResponse
	raw := recordedBody(t, "signal-history-catalog-api-p95-latency-01")
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	golden(t, "signal-history-unparsed", unparsed(t, raw, page))
}

func TestRecordedAnnotations(t *testing.T) {
	svc, m := newReplayService(t)
	ctx := context.Background()
	all, err := svc.Annotations(ctx, modelOf(m), "", m.Now.Add(-Retention), m.Now)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatal("no annotation recorded")
	}
	golden(t, "annotations", all)
	var page annotationsResponse
	raw := recordedBody(t, "annotations-example-shop-01")
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	golden(t, "annotations-unparsed", unparsed(t, raw, page))
}

// TODO: the recorded alerts (manifest alerts-01, alerts-01.json, golden/alerts.json) were edited by hand for the shared read
// of every model's alerts (the request is its query, the rows have a modelId): re-record them from the test model's tenant
// (go test -tags record, see doc.go) when the login allows. As they are they prove the parsing and one model's filter only.
func TestRecordedAlerts(t *testing.T) {
	svc, m := newReplayService(t)
	ctx := context.Background()
	month := m.Now.Add(-Retention)
	alerts, err := svc.Alerts(ctx, modelOf(m), "", month, m.Now)
	if err != nil {
		t.Fatal(err)
	}
	if len(alerts) == 0 {
		t.Fatal("no alert recorded")
	}
	for i := 1; i < len(alerts); i++ {
		if alerts[i].Fired.After(alerts[i-1].Fired) {
			t.Errorf("alerts not newest first at %d", i)
		}
	}
	golden(t, "alerts", alerts)

	fired, err := svc.FiredAlerts(ctx, month)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "fired-alerts", fired)

	// The alert GET that Acknowledge starts with, and the rules that decide whether it may be acknowledged.
	details, err := svc.AlertByID(ctx, alerts[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "alert", details)
	models, err := svc.Models(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := acknowledgeable(details, models); err != nil && details.State != "Closed" {
		t.Errorf("acknowledgeable: %v", err)
	}

	var page struct {
		Data []healthmodels.Alert `json:"data"`
	}
	raw := recordedBody(t, "alerts-01")
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	golden(t, "alerts-unparsed", unparsed(t, raw, page))
}

func TestRecordedResourceHealth(t *testing.T) {
	svc, m := newReplayService(t)
	ctx := context.Background()
	entities, err := svc.Entities(ctx, modelOf(m))
	if err != nil {
		t.Fatal(err)
	}
	var resource string
	for _, e := range entities {
		if e.Name == "storage" {
			resource = e.Properties.SignalGroups.AzureResource.AzureResourceID
		}
	}
	events, err := svc.ResourceHealthEvents(ctx, resource, m.Now.Add(-Retention), m.Now)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "resource-health", events)
	tenants, err := svc.ResourceTenants(ctx, []string{resource})
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "resource-tenants", tenants)

	var page struct {
		Value []healthmodels.ResourceHealthEvent `json:"value"`
	}
	raw := recordedBody(t, "resource-health-01")
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatal(err)
	}
	golden(t, "resource-health-unparsed", unparsed(t, raw, page))
}

func TestAnonymizer(t *testing.T) {
	a := newAnonymizer()
	in := `{"id":"/subscriptions/ABCDEF01-2345-6789-abcd-ef0123456789/resourceGroups/Real-RG/providers/X/y","rg":"real-rg","other":"/subscriptions/11111111-2345-6789-abcd-ef0123456789/resourcegroups/second","t":"abcdef01-2345-6789-abcd-ef0123456789","by":"jane.doe@contoso.com"}`
	got := a.text(in)
	want := `{"id":"/subscriptions/00000000-0000-0000-0000-000000000001/resourceGroups/rg-test/providers/X/y","rg":"rg-test","other":"/subscriptions/00000000-0000-0000-0000-000000000002/resourcegroups/rg-test-2","t":"00000000-0000-0000-0000-000000000001","by":"user@example.com"}`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if again := a.text(in); again != want {
		t.Errorf("not deterministic: %s", again)
	}
}

// Every recorded file is anonymized: only the fake GUIDs, no email, and the recorded model IDs are the fake ones.
func TestRecordingsAreAnonymous(t *testing.T) {
	m, dir := loadManifest(t)
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) < len(m.Interactions) {
		t.Fatalf("%d files for %d interactions", len(files), len(m.Interactions))
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range guidPattern.FindAllString(string(b), -1) {
			if !strings.HasPrefix(g, "00000000-0000-0000-0000-0000000") {
				t.Errorf("%s: GUID %s", f, g)
			}
		}
		for _, e := range emailPattern.FindAllString(string(b), -1) {
			if e != "user@example.com" {
				t.Errorf("%s: email %s", f, e)
			}
		}
		for _, g := range groupPattern.FindAllStringSubmatch(string(b), -1) {
			if !strings.HasPrefix(g[1], "rg-test") {
				t.Errorf("%s: resource group %s", f, g[1])
			}
		}
	}
}
