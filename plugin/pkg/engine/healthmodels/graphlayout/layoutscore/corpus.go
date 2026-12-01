package layoutscore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/graphlayout"
)

// The views a fixture is the graph of.
const (
	// ViewPage is the model page's graph: the models above in a row on top, the nested models in one row below.
	ViewPage = "page"
	// ViewDash is the dashboard panel's graph: nested models opened inline, no context rows.
	ViewDash = "dash"
)

// Fixture is one captured graph, anonymized: the layout's input and the labels' text lengths. Names are neutral
// (root, e1, n1, p1); titles and labels keep their length, and the order the root collation gives the titles.
type Fixture struct {
	Name string `json:"name"`
	View string `json:"view"`
	// OwnLabel is the model's own label on the model page (the name of the outline round its own cards)
	OwnLabel string        `json:"ownLabel,omitempty"`
	Nodes    []FixtureNode `json:"nodes"`
	Edges    [][2]string   `json:"edges"`
}

// FixtureNode is a card as the graph query's nodes frame has it, of what the layout and the outline checks read.
type FixtureNode struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	State     string `json:"state"`
	Kind      string `json:"kind"`
	ParentKey string `json:"parentKey"`
	// Model is the name of the card's model, the label of its outline
	Model string `json:"model,omitempty"`
}

// Request is the layout request the panel sends for the fixture.
func (f Fixture) Request() graphlayout.Request {
	req := graphlayout.Request{ContextRows: f.View == ViewPage}
	for _, n := range f.Nodes {
		req.Nodes = append(req.Nodes, graphlayout.Node{ID: n.ID, Title: n.Title, State: n.State})
		req.Origins = append(req.Origins, graphlayout.Origin{ID: n.ID, Kind: n.Kind, Parent: n.ParentKey})
	}
	for _, e := range f.Edges {
		req.Edges = append(req.Edges, graphlayout.Edge{Source: e[0], Target: e[1]})
	}
	return req
}

// Marshal is the fixture's file: one line for each card and link.
func (f Fixture) Marshal() []byte {
	var b bytes.Buffer
	line := func(v any) string {
		out, _ := json.Marshal(v)
		return string(out)
	}
	fmt.Fprintf(&b, "{\n \"name\": %s,\n \"view\": %s,\n", line(f.Name), line(f.View))
	if f.OwnLabel != "" {
		fmt.Fprintf(&b, " \"ownLabel\": %s,\n", line(f.OwnLabel))
	}
	b.WriteString(" \"nodes\": [\n")
	for i, n := range f.Nodes {
		fmt.Fprintf(&b, "  %s%s\n", line(n), comma(i, len(f.Nodes)))
	}
	b.WriteString(" ],\n \"edges\": [\n")
	for i, e := range f.Edges {
		fmt.Fprintf(&b, "  %s%s\n", line(e), comma(i, len(f.Edges)))
	}
	b.WriteString(" ]\n}\n")
	return b.Bytes()
}

func comma(i, n int) string {
	if i+1 < n {
		return ","
	}
	return ""
}

// Load reads every fixture in a folder, by file name.
func Load(dir string) ([]Fixture, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	var out []Fixture
	for _, f := range files {
		if filepath.Base(f) == BaselineFile {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var fx Fixture
		if err := json.Unmarshal(raw, &fx); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if fx.View != ViewPage && fx.View != ViewDash {
			return nil, fmt.Errorf("%s: view %q is neither %q nor %q", f, fx.View, ViewPage, ViewDash)
		}
		out = append(out, fx)
	}
	return out, nil
}

// BaselineFile is the baseline's name in the corpus folder.
const BaselineFile = "baseline.json"

// Profile is a fixture as one drawing lays it out: the model page's panel, the dashboard's panel, or the alert card's image
// (the dashboard's graph with the image's measures).
type Profile struct {
	Name    string
	Fixture Fixture
	Image   bool
	Options graphlayout.Options
	// Own is whether the outline of the model's own cards is drawn (the model page)
	Own bool
}

// Profiles are the drawings of a fixture: the page one has the page's layout, the dashboard one the dashboard's and the
// image's. The image has no lane margins and no frame crossing gap (graphlayout.ImageOptions).
func Profiles(f Fixture) []Profile {
	req := f.Request()
	panel := graphlayout.PanelOptions()
	panel.ContextRows = req.ContextRows
	panel.Origins = req.Origins
	if f.View == ViewPage {
		return []Profile{{Name: f.Name + "-page", Fixture: f, Options: panel, Own: true}}
	}
	image := graphlayout.ImageOptions()
	image.Origins = req.Origins
	return []Profile{
		{Name: f.Name + "-dash", Fixture: f, Options: panel},
		{Name: f.Name + "-image", Fixture: f, Options: image, Image: true},
	}
}

// groupsOf are the groups of a laid out profile, from the fixture's origins: the same the layout and the outlines use.
func groupsOf(l Laid) graphlayout.Groups {
	ids := make([]string, len(l.Profile.Fixture.Nodes))
	for i, n := range l.Profile.Fixture.Nodes {
		ids[i] = n.ID
	}
	return graphlayout.NewGroups(l.Profile.Fixture.Request().Origins, ids)
}

// Laid is a profile laid out: the cards and links and the outlines.
type Laid struct {
	Profile  Profile
	Layout   graphlayout.Layout
	Outlines []graphlayout.Outline
}

// Lay lays a profile out as the panel (or the image) does.
func Lay(p Profile) (Laid, error) {
	req := p.Fixture.Request()
	l, err := graphlayout.GraphContext(bg, req.Nodes, req.Edges, p.Options)
	if err != nil {
		return Laid{}, fmt.Errorf("%s: %w", p.Name, err)
	}
	return Laid{Profile: p, Layout: l, Outlines: graphlayout.Outlines(l, req.Origins, p.Options, p.Own)}, nil
}

func isOwn(kind string) bool { return kind == "" || strings.EqualFold(kind, graphlayout.KindOwn) }
