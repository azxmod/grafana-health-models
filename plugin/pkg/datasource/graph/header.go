package graph

import (
	"cmp"
	"context"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/log"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/datasource/core/incidents"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/states"
)

// entityHeader is one row for the entity view's header: Name, State, Type, Objective and Achieved (the share of the time range healthy, for
// a commitment; empty for any other entity), Incidents (those of the time range), and what the header's links need (Model, EntityName, Nested, ResourceURL, NestedModel, Icon, TypeIcon, Commitment).
func (d *Views) entityHeader(ctx context.Context, q core.Query, dq backend.DataQuery) (data.Frames, error) {
	e, err := d.Sources.Entity(ctx, q.ModelID, q.Entity)
	if err != nil {
		return nil, err
	}
	typeName, _ := d.TypeNameIcon(ctx, q.ModelID, *e)
	from, to := dq.TimeRange.From, dq.TimeRange.To
	if now := time.Now(); to.After(now) {
		to = now
	}
	var achieved *float64
	start, transitions, _, err := d.Sources.EntityHistory(ctx, q.ModelID, q.Entity, from, to)
	if err == nil {
		if e.Properties.HealthObjective != nil {
			gaps := d.ObjectiveGaps(ctx, q.ModelID, from, to)
			if a, ok := states.StateDurations(from, to, start, transitions, gaps[e.Name]).Achieved(); ok {
				achieved = &a
			}
		}
	}
	alerts, aerr := d.Opt().Alerts(ctx, q.ModelID, q.Entity, from, dq.TimeRange.To)
	var count int64
	if aerr == nil || core.IsNotSupported(aerr) {
		count = int64(len(incidents.Rows(ctx, d.AppHTTP, d.Grafana, q.ModelID, alerts, from, dq.TimeRange.To)))
	}
	nested := d.Opt().NestedModel(q.ModelID, *e)
	// The entity's Azure resource in the portal, for the header's link
	var resourceURL string
	if g := e.Properties.SignalGroups.AzureResource; g != nil && g.AzureResourceID != "" {
		tenants, err := d.Opt().ResourceTenants(ctx, q.ModelID, []string{g.AzureResourceID})
		if err != nil {
			log.DefaultLogger.Warn("Reading the resource's tenant failed", "error", err)
		}
		resourceURL = portalResourceURL(g.AzureResourceID, tenants)
	}
	return data.Frames{entityHeaderFrame(e, typeName, achieved, count, headerLinks{
		Model: q.ModelID, Entity: e.Name, Nested: q.ViaModel != "", ResourceURL: resourceURL,
		NestedModel: nested.ID, NestedModelName: nested.Name, Resources: d.Opt().HasResources(q.ModelID),
		Icon: core.EntityIcon(*e), TypeIcon: d.TypeIcon(ctx, q.ModelID, *e), Commitment: healthmodels.IsCommitment(*e, healthmodels.ModelName(q.ModelID))})}, nil
}

func entityHeaderFrame(e *healthmodels.Entity, typeName string, achieved *float64, incidents int64, links headerLinks) *data.Frame {
	p := e.Properties
	var objective *float64
	if p.HealthObjective != nil {
		o := *p.HealthObjective
		objective = &o
	}
	pct := &data.FieldConfig{Unit: "percent", Decimals: ptr(uint16(2))}
	return data.NewFrame("header",
		data.NewField("Name", nil, []string{core.DisplayName(*e)}),
		data.NewField("State", nil, []string{cmp.Or(p.HealthState, "Unknown")}),
		data.NewField("Type", nil, []string{typeName}),
		data.NewField("Objective", nil, []*float64{objective}).SetConfig(pct),
		data.NewField("Achieved", nil, []*float64{achieved}).SetConfig(pct),
		data.NewField("Incidents", nil, []int64{incidents}),
		// what the header's links need: the model and entity name the entity is in (a nested entity's own model, not the
		// one asked in), whether it is a nested entity, and its Azure resource's portal URL ("" for none)
		data.NewField("Model", nil, []string{links.Model}),
		data.NewField("EntityName", nil, []string{links.Entity}),
		data.NewField("Nested", nil, []bool{links.Nested}),
		data.NewField("ResourceURL", nil, []string{links.ResourceURL}),
		data.NewField("NestedModel", nil, []string{links.NestedModel}),
		data.NewField("Icon", nil, []string{links.Icon}),
		data.NewField("TypeIcon", nil, []string{links.TypeIcon}),
		data.NewField("Commitment", nil, []bool{links.Commitment}),
		data.NewField("Resources", nil, []bool{links.Resources}),
		data.NewField("NestedModelName", nil, []string{links.NestedModelName}))
}

// headerLinks is what the entity header's links are made of.
type headerLinks struct {
	Model, Entity string
	Nested        bool
	ResourceURL   string
	// NestedModel is the model the entity nests ("" when it nests none) and its name
	NestedModel, NestedModelName string
	// Icon and TypeIcon are the entity's icons (as its card picks them), Commitment whether it has a health objective that counts
	Icon, TypeIcon string
	Commitment     bool
	// Resources is whether the model's source has resources for its entities (the header leaves their facts out when not)
	Resources bool
}

func ptr[T any](v T) *T { return &v }
