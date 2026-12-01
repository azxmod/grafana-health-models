package format

import (
	"encoding/json"
	"strings"
	"unicode"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// validate checks what the structure can't say and builds the model.
func (p *parser) validate(f *File) *Model {
	if f.APIVersion != APIVersion {
		p.errorf("apiVersion", "should be %s", APIVersion)
	}
	if f.Kind != Kind {
		p.errorf("kind", "should be %s", Kind)
	}
	p.name("name", f.Name)
	p.tags("tags", f.Tags)

	p.tenant("tenant", f.Tenant)

	m := &Model{File: p.file, Model: healthmodels.Model{ID: Prefix + f.Name, Name: f.Name, Tags: f.Tags,
		Tenant: healthmodels.TenantKey(f.Tenant)}}
	if len(f.Entities) == 0 {
		p.errorf("entities", "a model needs at least its root entity (named %q, the model's name)", f.Name)
	}
	seen := map[string]int{}
	for i, fe := range f.Entities {
		path := index("entities", i)
		if p.name(key(path, "name"), fe.Name) {
			if j, dup := seen[fe.Name]; dup {
				p.errorf(key(path, "name"), "entities[%d] is already named %q", j, fe.Name)
			} else {
				seen[fe.Name] = i
			}
		}
		m.Entities = append(m.Entities, p.entity(path, fe))
	}
	m.Relationships = p.relationships(f, seen)
	return m
}

// name checks a model, entity or signal name; false when it's not valid.
func (p *parser) name(path, name string) bool {
	switch {
	case name == "":
		p.errorf(path, "required")
	case !namePattern.MatchString(name):
		p.errorf(path, "%q: letters, digits, '-' and '_', starting and ending with a letter or digit, at most 64", name)
	default:
		return true
	}
	return false
}

// tenant checks the model's tenant key: one line of text, at most healthmodels.MaxTenantKey characters; "" is not set.
func (p *parser) tenant(path, tenant string) {
	switch t := strings.TrimSpace(tenant); {
	case t == "" && tenant != "":
		p.errorf(path, "should be text, or left out for the Default tenant")
	case len([]rune(t)) > healthmodels.MaxTenantKey:
		p.errorf(path, "at most %d characters", healthmodels.MaxTenantKey)
	case strings.ContainsFunc(t, unicode.IsControl):
		p.errorf(path, "should be one line of text")
	}
}

func (p *parser) tags(path string, tags map[string]string) {
	for k := range tags {
		if strings.TrimSpace(k) == "" {
			p.errorf(path, "a tag needs a name")
		}
	}
}

func (p *parser) entity(path string, fe FileEntity) healthmodels.Entity {
	var e healthmodels.Entity
	e.Name = fe.Name
	pr := &e.Properties
	pr.DisplayName = fe.DisplayName
	if pr.DisplayName == "" {
		pr.DisplayName = fe.Name
	}
	pr.HealthState = "Unknown"
	pr.Impact = fe.Impact
	if pr.Impact == "" {
		pr.Impact = "Standard"
	} else if !oneOf(fe.Impact, healthmodels.Impacts) {
		p.errorf(key(path, "impact"), "%q isn't one of %s", fe.Impact, strings.Join(healthmodels.Impacts, ", "))
	}
	if o := fe.HealthObjective; o != nil && (*o <= 0 || *o > 100) {
		p.errorf(key(path, "healthObjective"), "should be a percentage above 0 and at most 100")
	}
	pr.HealthObjective = fe.HealthObjective
	if fe.Icon != "" {
		pr.Icon = &struct {
			IconName string `json:"iconName"`
		}{fe.Icon}
	}
	if t := strings.TrimSpace(fe.ResourceType); fe.ResourceType != "" {
		// Any type is accepted: the catalogs change at run time (the Custom catalog takes any row), so the
		// parser can't know the full set. An unknown type shows its last segment as words and no icon.
		switch {
		case t == "":
			p.errorf(key(path, "resourceType"), "is empty; name a resource type or leave it out")
		case len(t) > 200 || strings.ContainsFunc(t, unicode.IsControl):
			p.errorf(key(path, "resourceType"), "should be a resource type such as Microsoft.Sql/servers or AWS::S3::Bucket")
		default:
			pr.ResourceType = t
		}
	}
	p.tags(key(path, "tags"), fe.Tags)
	pr.Tags = fe.Tags
	pr.Alerts = p.alerts(key(path, "alerts"), fe.Alerts)
	if n := fe.Nests; n != nil {
		np := key(path, "nests")
		if n.Source != "" && n.Source != SourceKey {
			pr.Nests = p.externalNest(np, n)
		} else {
			pr.Nests = p.customNest(np, n)
		}
	}
	pr.SignalGroups.Dependencies = p.dependencies(key(path, "dependencies"), fe.Dependencies)

	var signals []healthmodels.Signal
	seen := map[string]int{}
	for i, fs := range fe.Signals {
		sp := index(key(path, "signals"), i)
		if p.name(key(sp, "name"), fs.Name) {
			if j, dup := seen[fs.Name]; dup {
				p.errorf(key(sp, "name"), "signals[%d] is already named %q", j, fs.Name)
			} else {
				seen[fs.Name] = i
			}
		}
		signals = append(signals, p.signal(sp, fs))
	}
	if len(signals) > 0 {
		pr.SignalGroups.Datasources = &struct {
			Signals []healthmodels.Signal `json:"signals"`
		}{signals}
	}
	return e
}

// alerts checks an entity's alerts: a severity is required for each state that has one, and a state left out has no
// alert. alerts: with neither state is the same as none.
func (p *parser) alerts(path string, fa *FileAlerts) *healthmodels.EntityAlerts {
	if fa == nil {
		return nil
	}
	one := func(state string, a *FileAlert) *healthmodels.AlertConfig {
		if a == nil {
			return nil
		}
		sp := key(path, state)
		switch {
		case a.Severity == "":
			p.errorf(key(sp, "severity"), "is required: one of %s", strings.Join(healthmodels.AlertSeverities, ", "))
		case !oneOf(a.Severity, healthmodels.AlertSeverities):
			p.errorf(key(sp, "severity"), "%q isn't one of %s", a.Severity, strings.Join(healthmodels.AlertSeverities, ", "))
		}
		return &healthmodels.AlertConfig{Severity: a.Severity}
	}
	out := &healthmodels.EntityAlerts{Degraded: one("degraded", fa.Degraded), Unhealthy: one("unhealthy", fa.Unhealthy)}
	if out.Degraded == nil && out.Unhealthy == nil {
		return nil
	}
	return out
}

func (p *parser) dependencies(path string, fd *FileDependencies) *healthmodels.DependenciesRule {
	if fd == nil {
		return &healthmodels.DependenciesRule{AggregationType: "WorstOf"}
	}
	d := &healthmodels.DependenciesRule{AggregationType: fd.AggregationType, DegradedThreshold: fd.DegradedThreshold,
		UnhealthyThreshold: fd.UnhealthyThreshold, Unit: fd.Unit, IgnoreUnknown: fd.IgnoreUnknown}
	switch d.AggregationType {
	case "":
		p.errorf(key(path, "aggregationType"), "required (%s)", strings.Join(healthmodels.AggregationTypes, ", "))
	case "WorstOf", "BestOf":
		if d.DegradedThreshold != nil || d.UnhealthyThreshold != nil || d.Unit != "" {
			p.errorf(path, "thresholds and unit are only for MinHealthy and MaxNotHealthy")
		}
	case "MinHealthy", "MaxNotHealthy":
		if !oneOf(d.Unit, Values(AggregationUnits)) {
			p.errorf(key(path, "unit"), "%s needs a unit (%s)", d.AggregationType, strings.Join(Values(AggregationUnits), ", "))
		}
		if d.DegradedThreshold == nil && d.UnhealthyThreshold == nil {
			p.errorf(path, "%s needs a degradedThreshold, an unhealthyThreshold or both", d.AggregationType)
		}
		for _, t := range []struct {
			name string
			v    *float64
		}{{"degradedThreshold", d.DegradedThreshold}, {"unhealthyThreshold", d.UnhealthyThreshold}} {
			if t.v != nil && (*t.v < 0 || d.Unit == "Percentage" && *t.v > 100) {
				p.errorf(key(path, t.name), "should be at least 0 (and at most 100 for Percentage)")
			}
		}
		if dt, ut := d.DegradedThreshold, d.UnhealthyThreshold; dt != nil && ut != nil {
			// MinHealthy: degraded below dt healthy children, unhealthy below ut; MaxNotHealthy: above them
			if d.AggregationType == "MinHealthy" && *ut > *dt {
				p.errorf(key(path, "unhealthyThreshold"), "MinHealthy: should be at most degradedThreshold")
			}
			if d.AggregationType == "MaxNotHealthy" && *ut < *dt {
				p.errorf(key(path, "unhealthyThreshold"), "MaxNotHealthy: should be at least degradedThreshold")
			}
		}
	default:
		p.errorf(key(path, "aggregationType"), "%q isn't one of %s", d.AggregationType, strings.Join(healthmodels.AggregationTypes, ", "))
	}
	return d
}

func (p *parser) signal(path string, fs FileSignal) healthmodels.Signal {
	s := healthmodels.Signal{Name: fs.Name, DisplayName: fs.DisplayName, SignalKind: healthmodels.SignalKindDatasourceQuery,
		DataUnit: fs.DataUnit, Reducer: fs.Reducer}
	s.Status.HealthState = "Unknown"
	if fs.Datasource == nil || strings.TrimSpace(fs.Datasource.UID) == "" {
		p.errorf(key(path, "datasource"), "required: the datasource's uid (and type), as in a panel's target")
	} else {
		s.Datasource = &healthmodels.DatasourceRef{Type: fs.Datasource.Type, UID: fs.Datasource.UID}
	}
	if len(fs.Query) == 0 {
		p.errorf(key(path, "query"), "required: the datasource's query model, as in a panel's target (e.g. a Prometheus expr)")
	} else if q, err := json.Marshal(fs.Query); err != nil {
		p.errorf(key(path, "query"), "can't be turned into JSON: %v", err)
	} else {
		s.Query = q
	}
	if fs.Reducer != "" && !oneOf(fs.Reducer, Reducers) {
		p.errorf(key(path, "reducer"), "%q isn't one of %s", fs.Reducer, strings.Join(Reducers, ", "))
	}
	// Without one it stays empty: the evaluator's default interval applies
	s.RefreshInterval = fs.RefreshInterval
	if s.RefreshInterval != "" {
		if d, ok := healthmodels.ParseDuration(fs.RefreshInterval); !ok || d < minRefresh {
			p.errorf(key(path, "refreshInterval"), "%q should be an ISO 8601 duration of at least 10 seconds (PT30S, PT1M, PT5M, …)", fs.RefreshInterval)
		}
	}
	r := fs.EvaluationRules
	if r.DegradedRule == nil && r.UnhealthyRule == nil {
		p.errorf(key(path, "evaluationRules"), "required: a degradedRule, an unhealthyRule or both")
	}
	s.EvaluationRules.DegradedRule = p.rule(key(key(path, "evaluationRules"), "degradedRule"), r.DegradedRule)
	s.EvaluationRules.UnhealthyRule = p.rule(key(key(path, "evaluationRules"), "unhealthyRule"), r.UnhealthyRule)
	return s
}

func (p *parser) rule(path string, fr *FileRule) *healthmodels.Rule {
	if fr == nil {
		return nil
	}
	switch {
	case fr.Operator == "Dynamic":
		p.errorf(key(path, "operator"), "Dynamic thresholds are Azure's; a custom signal needs a static operator (%s)", strings.Join(Values(Operators), ", "))
	case !oneOf(fr.Operator, Values(Operators)):
		p.errorf(key(path, "operator"), "%q isn't one of %s", fr.Operator, strings.Join(Values(Operators), ", "))
	}
	if fr.Threshold == nil {
		p.errorf(key(path, "threshold"), "required")
	}
	return &healthmodels.Rule{Operator: fr.Operator, Threshold: fr.Threshold}
}
