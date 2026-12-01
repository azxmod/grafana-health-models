package evaluator

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// model is a model file: the root <name> with one child, web, whose signal latency is Unhealthy above 1; both alert when Unhealthy (the root Sev0, web Sev1).
func model(name string) string {
	return "apiVersion: healthmodels.azxmod.github.io/v1\nkind: HealthModel\nname: " + name + "\nentities:\n  - name: " + name + "\n    alerts: { unhealthy: { severity: Sev0 } }" +
		"\n  - name: web\n    alerts: { unhealthy: { severity: Sev1 } }\n    signals:\n      - name: latency\n        datasource: { uid: testdata }\n        query: { scenarioId: random_walk }\n" +
		"        evaluationRules: { unhealthyRule: { operator: GreaterThan, threshold: 1 } }\nrelationships:\n  - { parent: " + name + ", child: web }\n"
}

// newSource is the custom source on dir, its files read at once.
func newSource(dir string) (*custom.Source, *time.Time) {
	return custom.New(dir), nil
}
