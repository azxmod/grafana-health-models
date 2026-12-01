package customeval

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// nestedRootFrame is one datasource's nestedRoot answer: rows of model name, ID, state and error.
func nestedRootFrame(rows ...[4]string) frames.Frame {
	f := frames.Frame{Name: "nestedRoot", Cols: map[string][]any{}}
	for _, r := range rows {
		f.Cols["Model"] = append(f.Cols["Model"], r[0])
		f.Cols["id"] = append(f.Cols["id"], r[1])
		f.Cols["Type"] = append(f.Cols["Type"], "Azure Monitor")
		f.Cols["State"] = append(f.Cols["State"], r[2])
		f.Cols["Error"] = append(f.Cols["Error"], r[3])
	}
	return f
}

func remoteOf(answers map[string][]frames.Frame, asked *[]map[string]any) Remote {
	return Remote{Frames: func(_ context.Context, q map[string]any) ([]frames.Frame, error) {
		*asked = append(*asked, q)
		name, _ := q["modelName"].(string)
		if id, _ := q["modelId"].(string); id != "" {
			name = id
		}
		return answers[name], nil
	}}
}

func TestRemoteRootStates(t *testing.T) {
	var asked []map[string]any
	shop := [4]string{"example-shop", "/azure/a/example-shop", "Degraded", ""}
	r := remoteOf(map[string][]frames.Frame{
		// two datasources that both see example-shop: one model, the same ID twice (in another case)
		"example-shop":   {nestedRootFrame(shop), nestedRootFrame([4]string{"example-shop", "/AZURE/a/example-shop", "Degraded", ""})},
		"hm-broken": {nestedRootFrame([4]string{"hm-broken", "/azure/a/hm-broken", "", "403 Forbidden"})},
		"twin":      {nestedRootFrame([4]string{"twin", "/azure/a/twin", "Healthy", ""}, [4]string{"twin", "/azure/b/twin", "Healthy", ""})},
		// named by ID, one model
		"/azure/b/twin": {nestedRootFrame([4]string{"twin", "/azure/b/twin", "Healthy", ""})},
	}, &asked)
	byName := func(n string) healthmodels.Nesting { return healthmodels.Nesting{Source: "azure", Name: n} }
	byID := healthmodels.Nesting{Source: "azure", ModelID: "/azure/b/twin"}
	got := r.RootStates(context.Background(), []healthmodels.Nesting{byName("example-shop"), byName("hm-broken"), byName("nowhere"), byName("twin"), byID})
	if g := got[byName("example-shop")]; g.State != "Degraded" || g.ModelID != "/azure/a/example-shop" || g.Err != "" || g.Source != "Azure Monitor" {
		t.Errorf("example-shop (seen by two datasources) = %+v", g)
	}
	for name, want := range map[string]string{"hm-broken": "403 Forbidden", "nowhere": "isn't in the source", "twin": "more than one model of Azure Monitor"} {
		if g := got[byName(name)]; g.State != "" || !strings.Contains(g.Err, want) {
			t.Errorf("%s = %+v, want an error with %q", name, g, want)
		}
	}
	if g := got[byID]; g.State != "Healthy" || g.ModelID != "/azure/b/twin" {
		t.Errorf("by ID = %+v", g)
	}
	if len(asked) != 5 || asked[0]["queryType"] != "nestedRoot" || asked[0]["source"] != "azure" {
		t.Errorf("one nestedRoot query per nested model: %v", asked)
	}
}

func TestRemoteRootStatesWhenTheSourceCantBeRead(t *testing.T) {
	r := Remote{Frames: func(context.Context, map[string]any) ([]frames.Frame, error) { return nil, errors.New("no datasource") }}
	n := healthmodels.Nesting{Source: "azure", Name: "example-shop"}
	if g := r.RootStates(context.Background(), []healthmodels.Nesting{n})[n]; g.State != "" || !strings.Contains(g.Err, "no datasource") {
		t.Errorf("= %+v", g)
	}
	if g := (Remote{}).RootStates(context.Background(), []healthmodels.Nesting{n})[n]; g.Err == "" {
		t.Errorf("without frames = %+v", g)
	}
}
