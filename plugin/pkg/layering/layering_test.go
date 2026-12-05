package layering

import (
	"encoding/json"
	"os/exec"
	"slices"
	"sort"
	"strings"
	"testing"
)

const module = "github.com/azxmod/grafana-health-models/pkg/"

// layers are the app's layers, lowest first; a package imports its own layer or a lower one. The engine is the lowest:
// what a server without Grafana would share (docs/contributing/design/packages.md).
var layers = []string{"engine", "platform", "features", "app", "cmd"}

// apart are the packages of the datasource's process: they import the engine, never the app's layers.
var apart = []string{"datasource"}

// engineLayers are the engine's own layers, lowest first, as engine/<name>; engineApart are its sources and the
// Azure clients, which import no notifier or channel.
var (
	engineLayers = [][]string{{"healthmodels", "frames", "ids"}, {"db", "state", "ownership", "rendering", "settingsfile"}, {"notify"}, {"channels"}}
	engineApart  = []string{"sources", "azure"}
)

// grafanaOnly are the modules that tie code to Grafana: a plugin's runtime (the SDK, its logger, errors and request
// config) and Grafana's Azure settings. The engine imports neither; other github.com/grafana/ libraries that work
// without Grafana are fine.
var grafanaOnly = []string{"github.com/grafana/grafana-plugin-sdk-go", "github.com/grafana/grafana-azure-sdk-go"}

// allowed are the imports that break a rule today, each with the reason; the key is "importer -> imported", as paths
// under pkg.
var allowed = map[string]string{}

type pkgInfo struct {
	ImportPath                         string
	Imports, TestImports, XTestImports []string
}

// top is the first path element: the layer, or the family of the datasource's process.
func top(r string) string { return strings.SplitN(r, "/", 2)[0] }

func rank(r string) int { return slices.Index(layers, top(r)) }

// inEngine is the path under engine/, "" for a package outside it.
func inEngine(r string) string {
	rest, _ := strings.CutPrefix(r, "engine/")
	if rest == r {
		return ""
	}
	return rest
}

// engineRank is the engine layer of a path under engine/, -1 for its apart packages.
func engineRank(r string) int {
	for i, l := range engineLayers {
		if slices.Contains(l, top(r)) {
			return i
		}
	}
	return -1
}

func isGrafanaOnly(imp string) bool {
	return slices.ContainsFunc(grafanaOnly, func(m string) bool { return imp == m || strings.HasPrefix(imp, m+"/") })
}

func isTestHelper(r string) bool {
	return strings.HasSuffix(r[strings.LastIndex(r, "/")+1:], "test")
}

// feature is the folder under features that holds the package (its subpackages are the same feature).
func feature(r string) string {
	parts := strings.Split(r, "/")
	if len(parts) < 2 || parts[0] != "features" {
		return ""
	}
	return parts[1]
}

func TestImportDirection(t *testing.T) {
	out, err := exec.Command("go", "list", "-json", module+"...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	used := map[string]bool{}
	var problems []string
	for dec.More() {
		var p pkgInfo
		if err := dec.Decode(&p); err != nil {
			t.Fatal(err)
		}
		from, ok := strings.CutPrefix(p.ImportPath, module)
		if !ok {
			continue
		}
		imports := slices.Concat(p.Imports, p.TestImports, p.XTestImports)
		for _, imp := range imports {
			if inEngine(from) != "" && isGrafanaOnly(imp) {
				problems = append(problems, from+" -> "+imp+": the engine needs no Grafana (no plugin SDK, no Grafana Azure settings)")
				continue
			}
			to, ok := strings.CutPrefix(imp, module)
			if !ok || to == from {
				continue
			}
			key := from + " -> " + to
			bad := ""
			ef, et := inEngine(from), inEngine(to)
			switch {
			case ef != "" && et == "":
				bad = "the engine imports nothing outside it"
			case ef != "" && slices.Contains(engineApart, top(ef)) && engineRank(et) > 0:
				bad = "the sources and the Azure clients import no notifier or channel"
			case ef != "" && engineRank(ef) >= 0 && engineRank(et) > engineRank(ef):
				bad = "imports a higher engine layer"
			case slices.Contains(apart, top(from)) && rank(to) > 0:
				bad = "the datasource's process and the clients import no app layer"
			case rank(from) >= 0 && rank(to) > rank(from):
				bad = "imports a higher layer"
			case top(from) == "features" && top(to) == "features" && feature(from) != feature(to) && !isTestHelper(to):
				bad = "a feature imports another feature; what two share moves down"
			}
			if bad == "" {
				continue
			}
			if _, ok := allowed[key]; ok {
				used[key] = true
				continue
			}
			problems = append(problems, key+": "+bad)
		}
	}
	for k := range allowed {
		if !used[k] {
			problems = append(problems, k+": allowed but no longer imported; remove it from allowed")
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

// TestEngineNeedsNoGrafana checks what the engine pulls in through every package it imports, its tests included:
// TestImportDirection sees only the engine's own imports, so a library that brings in the plugin SDK would pass it.
func TestEngineNeedsNoGrafana(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-test", "-f", "{{.ImportPath}}", module+"engine/...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for dep := range strings.Lines(string(out)) {
		// A test variant is listed as "path [path.test]"
		dep, _, _ = strings.Cut(strings.TrimSpace(dep), " ")
		if isGrafanaOnly(dep) {
			t.Errorf("the engine depends on %s (go list -deps -test %sengine/...): the engine needs no Grafana", dep, module)
		}
	}
}
