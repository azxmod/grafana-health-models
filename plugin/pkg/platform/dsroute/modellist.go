package dsroute

import (
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// ModelRow is one model of the datasources' model list (the `modelList` query's rows).
type ModelRow struct {
	// ID is the model's ID (the frame's value column), Name the model's own name (the name column; never text, the
	// picker's label, which carries "· in <model>" for a nested model)
	ID, Name                            string
	Tenant, TenantName                  string
	Subscription, ResourceGroup, Source string
	Description                         string
}

// ModelList is the answer of the `modelList` query, typed: the union of the datasources' frames as one list. Each
// reader decides what a partial list means for it; the list only says what it saw.
type ModelList struct {
	// Rows are every row of every frame, in the datasources' order, a model of two datasources twice (see Distinct)
	Rows []ModelRow
	// Partial: some frame says its list is missing what a failed source would have added (the union's marker frame
	// counts, see Failed)
	Partial bool
	// Failed: the union's marker frame is there (partial, no columns): a whole datasource failed or listed nothing, so
	// what it would have judged is unknown. A source that failed inside an answering datasource is in Unjudged
	Failed bool
	// unjudged are the IDs asked about (the query's check) whose absence from the list means nothing, by lower case
	unjudged map[string]bool
}

// Unjudged is whether the model was asked about (the query's check) and its source could not say whether it exists.
func (l ModelList) Unjudged(id string) bool {
	return l.unjudged[strings.ToLower(strings.TrimSpace(id))]
}

// ReadModelList decodes the frames of a `modelList` query.
func ReadModelList(fs []frames.Frame) ModelList {
	l := ModelList{unjudged: map[string]bool{}}
	for _, f := range fs {
		if f.Partial {
			l.Partial = true
			if len(f.Cols) == 0 {
				l.Failed = true
			}
		}
		for _, id := range f.Unjudged {
			l.unjudged[strings.ToLower(strings.TrimSpace(id))] = true
		}
		for i := range f.Cols["value"] {
			l.Rows = append(l.Rows, ModelRow{ID: f.Str("value", i), Name: f.Str("name", i), Tenant: f.Str("tenant", i),
				TenantName: f.Str("tenantName", i), Subscription: f.Str("subscription", i), ResourceGroup: f.Str("resourceGroup", i),
				Source: f.Str("source", i), Description: f.Str("description", i)})
		}
	}
	return l
}

// IDs are the IDs of the rows that have one.
func (l ModelList) IDs() []string {
	var out []string
	for _, r := range l.Rows {
		if r.ID != "" {
			out = append(out, r.ID)
		}
	}
	return out
}

// Find is the first row with the ID, without regard to case and surrounding space.
func (l ModelList) Find(id string) (ModelRow, bool) {
	id = strings.TrimSpace(id)
	for _, r := range l.Rows {
		if strings.EqualFold(r.ID, id) {
			return r, true
		}
	}
	return ModelRow{}, false
}

// Distinct are the rows with an ID, a model once (without regard to case): the first datasource's row, which is the
// model's owner's.
func (l ModelList) Distinct() []ModelRow {
	seen := map[string]bool{}
	var out []ModelRow
	for _, r := range l.Rows {
		if k := strings.ToLower(r.ID); r.ID != "" && !seen[k] {
			seen[k] = true
			out = append(out, r)
		}
	}
	return out
}
