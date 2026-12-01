package status

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/references"
)

// modelList lists every source's models; a source that fails is left out (logged), unless all do; the frame's meta.custom.partial says one was, and unjudged which of the IDs in the query's check have no complete listing behind them.
func (d *Views) modelList(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	list, failed, listings, err := d.ListModelsBySource(ctx)
	if err != nil {
		return nil, err
	}
	var text, value, name, kind, tenant, tenantName, source, subscription, resourceGroup []string
	var usedBy []int64
	var main []bool
	names := d.tenantNames(ctx, list)
	refs := d.RefIndexFrom(ctx, list, listings)
	// The models the lists name come first: the own default, the teams' default models, the favorites
	first := append([]string{q.DefaultModel}, q.DefaultModels...)
	first = append(first, q.Favorites...)
	for _, m := range pickerOrder(mainFirst(list, refs), first) {
		text, value, name, kind, tenant = append(text, nestedLabel(m, refs)), append(value, m.ID), append(name, m.Name), append(kind, m.Type), append(tenant, m.TenantOf())
		tenantName = append(tenantName, names[m.ID])
		source, resourceGroup = append(source, m.Source), append(resourceGroup, m.ResourceGroup)
		subscription = append(subscription, m.SubscriptionOf())
		usedBy, main = append(usedBy, int64(refs.Count(m.ID))), append(main, refs.Main(m.ID))
	}
	f := core.VariableFrame(text, value)
	// The model's own name (text is the picker's label, with the nested suffix): what names are matched against
	f.Fields = append(f.Fields, data.NewField("name", nil, core.OrEmpty(name)))
	// The model's type, which the pickers show as the option's description
	f.Fields = append(f.Fields, data.NewField("description", nil, core.OrEmpty(kind)))
	// The model's tenant key (healthmodels.Model.TenantOf), which the Tenants tab and the cards name
	f.Fields = append(f.Fields, data.NewField("tenant", nil, core.OrEmpty(tenant)), data.NewField("tenantName", nil, core.OrEmpty(tenantName)))
	// Where the model lives, for the settings file's narrowing: its source, Azure subscription and resource group
	f.Fields = append(f.Fields, data.NewField("source", nil, core.OrEmpty(source)), data.NewField("subscription", nil, core.OrEmpty(subscription)), data.NewField("resourceGroup", nil, core.OrEmpty(resourceGroup)))
	// How many models reference the model (usedBy) and whether it is a main model (no other references it; false while
	// the index can't say, meta.custom.referencesComplete)
	f.Fields = append(f.Fields, data.NewField("usedBy", nil, usedBy), data.NewField("main", nil, main))
	// A source that failed is missing from the list: the app must not read a model's absence as it being gone
	custom := map[string]any{"referencesComplete": refs.Complete()}
	if len(failed) > 0 {
		custom["partial"] = true
	}
	// Of the IDs asked about, the ones whose source did not answer with models and without definitions left out: an
	// empty answer is also what a lost permission gives, so a missing model is not known to be gone
	var unjudged []string
	for _, id := range q.Check {
		if !d.Sources.Judged(listings, id) {
			unjudged = append(unjudged, id)
		}
	}
	if len(unjudged) > 0 {
		custom["unjudged"] = unjudged
	}
	if len(custom) > 0 {
		f.Meta = &data.FrameMeta{Custom: custom}
	}
	return data.Frames{f}, nil
}

// mainFirst orders the models for the picker: the main ones by name, then the nested ones by name. Until the references
// are all known no model is known to be nested, so they are all in one run by name.
func mainFirst(list []healthmodels.Model, refs *references.Index) []healthmodels.Model {
	out := slices.Clone(list)
	slices.SortStableFunc(out, func(a, b healthmodels.Model) int {
		if na, nb := refs.Count(a.ID) > 0, refs.Count(b.ID) > 0; na != nb {
			if na {
				return 1
			}
			return -1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return out
}

// nestedLabel is the model's name for the picker: "<name> · in <model>" for a model nested in one, "<name> · in N
// models" in several, just the name for a main model.
func nestedLabel(m healthmodels.Model, refs *references.Index) string {
	in := refs.Referrers(m.ID)
	switch len(in) {
	case 0:
		return m.Name
	case 1:
		return m.Name + " · in " + cmp.Or(in[0].Name, healthmodels.ModelName(in[0].Model))
	}
	return fmt.Sprintf("%s · in %d models", m.Name, len(in))
}

// pickerOrder puts the models the lists name first, in the order of the lists (IDs, ignoring case like ARM): the
// viewer's own default, the default models of the teams, the favorites. Each model is listed once; the rest keep their
// order, and an ID no model has is skipped.
func pickerOrder(list []healthmodels.Model, first []string) []healthmodels.Model {
	taken := make([]bool, len(list))
	out := make([]healthmodels.Model, 0, len(list))
	for _, id := range first {
		if id == "" {
			continue
		}
		if i := slices.IndexFunc(list, func(m healthmodels.Model) bool { return strings.EqualFold(m.ID, id) }); i >= 0 && !taken[i] {
			taken[i] = true
			out = append(out, list[i])
		}
	}
	for i, m := range list {
		if !taken[i] {
			out = append(out, m)
		}
	}
	return out
}

func (d *Views) entityList(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	entities, err := d.Sources.Entities(ctx, q.ModelID)
	if err != nil {
		return nil, err
	}
	// Beside text and value (what the pickers read): the resource type's icon, the parent's title (told apart when
	// names repeat) and whether it is the root (the model)
	rels, _ := d.Sources.Relationships(ctx, q.ModelID)
	titles := map[string]string{}
	for _, e := range entities {
		titles[e.Name] = core.DisplayName(e)
	}
	parents := map[string]string{}
	for _, r := range rels {
		parents[r.Properties.ChildEntityName] = titles[r.Properties.ParentEntityName]
	}
	root := healthmodels.ModelName(q.ModelID)
	var text, value, icon, parent []string
	var isRoot []bool
	rootName := healthmodels.RootEntity(entities, rels, root)
	nested := d.nestedEntities(ctx, q)
	for _, e := range entities {
		if bool(q.ExcludeRoot) && e.Name == rootName {
			continue
		}
		text, value = append(text, core.DisplayName(e)), append(value, e.Name)
		icon, parent = append(icon, d.TypeIcon(ctx, q.ModelID, e)), append(parent, parents[e.Name])
		isRoot = append(isRoot, strings.EqualFold(e.Name, root))
		// With the nested models open, their entities follow their nesting entity, indented by depth; the value is the
		// path id the graph uses
		for _, x := range nested[e.Name] {
			text = append(text, strings.Repeat("\u00a0\u00a0\u00a0", x.Depth)+core.DisplayName(x.Entity))
			value, icon = append(value, x.Key), append(icon, d.TypeIcon(ctx, x.ModelID, x.Entity))
			parent, isRoot = append(parent, core.DisplayName(e)), append(isRoot, false)
		}
	}
	f := core.VariableFrame(text, value)
	f.Fields = append(f.Fields, data.NewField("icon", nil, icon), data.NewField("parent", nil, parent), data.NewField("root", nil, isRoot))
	return data.Frames{f}, nil
}

func (d *Views) signalList(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	e, err := d.Sources.Entity(ctx, q.ModelID, q.Entity)
	if err != nil {
		return nil, err
	}
	var text, value []string
	nested := d.Opt().NestedModel(q.ModelID, *e)
	for _, s := range e.Properties.SignalGroups.AllSignals() {
		label := cmp.Or(s.DisplayName, s.Name)
		if name, ok := healthmodels.NestedSignalName(s, nested.Name); ok {
			label = name
		}
		text, value = append(text, label), append(value, s.Name)
	}
	// Resource health has states but no values, so it has no chart; the entity timeline shows it.
	return data.Frames{core.VariableFrame(text, value)}, nil
}

func (d *Views) dependencyList(ctx context.Context, q core.Query, _ backend.DataQuery) (data.Frames, error) {
	children, err := d.Children(ctx, q)
	if err != nil {
		return nil, err
	}
	var text, value []string
	for _, c := range children {
		text, value = append(text, core.DisplayName(c)), append(value, c.Name)
	}
	return data.Frames{core.VariableFrame(text, value)}, nil
}

// nestedEntities are the entities of the nested models opened below the model's entities (q.ExpandNested: all, or the
// failing path), by the root-model entity they are under, in the order the expansion opens them.
func (d *Views) nestedEntities(ctx context.Context, q core.Query) map[string][]healthmodels.ExpandedEntity {
	if q.ExpandNested == "" {
		return nil
	}
	depth := 0
	if s, err := d.Settings(ctx); err == nil {
		depth = s.NestingDepth
	}
	exp, err := healthmodels.ExpandNested(ctx, core.NestedExpander{Env: d.Env}, q.ModelID, "", depth, q.ExpandNested == core.ExpandAll)
	if err != nil {
		return nil
	}
	out := map[string][]healthmodels.ExpandedEntity{}
	for _, x := range exp.Entities {
		if x.More > 0 {
			continue
		}
		out[x.Top] = append(out[x.Top], x)
	}
	return out
}
