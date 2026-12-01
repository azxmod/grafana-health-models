package format

import (
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

const alertsModel = `apiVersion: healthmodels.azxmod.github.io/v1
kind: HealthModel
name: a
entities:
  - name: a
    alerts: {}
  - name: web
    alerts:
      degraded: { severity: Sev3 }
      unhealthy: { severity: Sev0 }
  - name: queue
    alerts:
      unhealthy: { severity: Sev1 }
  - name: db
relationships:
  - { parent: a, child: web }
  - { parent: a, child: queue }
  - { parent: a, child: db }
`

// An entity's alerts are its Degraded and Unhealthy alerts with a severity each; without them it doesn't alert.
func TestParseAlertsPerEntity(t *testing.T) {
	m, errs := Parse("a.yaml", []byte(alertsModel))
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	root, web, queue, db := m.Entities[0], m.Entities[1], m.Entities[2], m.Entities[3]
	if c := healthmodels.AlertFor(web, "Degraded"); c == nil || c.Severity != "Sev3" {
		t.Errorf("web Degraded = %v, want Sev3", c)
	}
	if c := healthmodels.AlertFor(web, "Unhealthy"); c == nil || c.Severity != "Sev0" {
		t.Errorf("web Unhealthy = %v, want Sev0", c)
	}
	if healthmodels.AlertFor(queue, "Degraded") != nil || healthmodels.AlertFor(queue, "Unhealthy") == nil {
		t.Errorf("queue alerts = %+v, want Unhealthy only", queue.Properties.Alerts)
	}
	if healthmodels.HasAlerts(db) || healthmodels.HasAlerts(root) {
		t.Error("an entity without alerts, or with an empty alerts, alerts")
	}
}

func TestParseAlertsErrors(t *testing.T) {
	for name, tc := range map[string]struct{ replace, with, want string }{
		"unknown severity": {"severity: Sev3", "severity: Sev5", `a.yaml:9: entities[1].alerts.degraded.severity: "Sev5" isn't one of Sev0, Sev1, Sev2, Sev3, Sev4`},
		"no severity":      {"degraded: { severity: Sev3 }", "degraded: {}", "a.yaml:9: entities[1].alerts.degraded.severity: is required"},
		"unknown state":    {"unhealthy: { severity: Sev1 }", "critical: { severity: Sev1 }", "a.yaml:13: entities[2].alerts.critical: unknown field (degraded, unhealthy)"},
	} {
		t.Run(name, func(t *testing.T) {
			_, errs := Parse("a.yaml", []byte(strings.Replace(alertsModel, tc.replace, tc.with, 1)))
			var all []string
			for _, e := range errs {
				all = append(all, e.Error())
			}
			for _, e := range all {
				if strings.HasPrefix(e, tc.want) {
					return
				}
			}
			t.Errorf("errors:\n%s\nwant one starting %q", strings.Join(all, "\n"), tc.want)
		})
	}
}
