package graphlayout

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
)

var testOptions = Options{CardWidth: 100, CardHeight: 40}

func at(id string, x, y float64) PositionedNode {
	return PositionedNode{Node: Node{ID: id}, X: x, Y: y}
}

func keysOf(list []Outline) []string {
	var keys []string
	for _, o := range list {
		keys = append(keys, o.Key)
	}
	return keys
}

func TestOutlinesNeedOrigins(t *testing.T) {
	l := Layout{Nodes: []PositionedNode{at("a", 0, 0)}}
	if got := Outlines(l, nil, testOptions, true); got != nil {
		t.Errorf("outlines without origins = %v", got)
	}
	own := []Origin{{ID: "a", Kind: KindOwn}}
	if got := Outlines(l, own, testOptions, false); len(got) != 0 {
		t.Errorf("a model without nested models or context has outlines: %v", got)
	}
}

// The cards that share a parent are one outline, inside the outline of the card that opened their model; each
// outline covers its cards row by row, and none reaches a card of another model.
func TestOutlinesOfNestedModels(t *testing.T) {
	l := Layout{Nodes: []PositionedNode{
		at("web", 0, 0), at("web|api", 0, 100), at("web|api|db", 0, 200), at("web|queue", 200, 100), at("other", 600, 200),
	}}
	origins := []Origin{
		{"web", KindOwn, ""}, {"web|api", KindNested, "web"}, {"web|api|db", KindNested, "web|api"},
		{"web|queue", KindNested, "web"}, {"other", KindOwn, ""},
	}
	// plainOutlines is checked apart: with the box left as rows, what the rows cover shows
	list := Outlines(l, origins, testOptions, false)
	if got, want := keysOf(list), []string{"web", "web|api"}; !slices.Equal(got, want) {
		t.Fatalf("outlines = %v, want %v", got, want)
	}
	outer, inner := list[0], list[1]
	if !slices.Equal(outer.Members, []string{"web|api", "web|api|db", "web|queue"}) || !slices.Equal(inner.Members, []string{"web|api|db"}) {
		t.Errorf("members: %v, %v", outer.Members, inner.Members)
	}
	// the outer one grows by NEST_PAD for the model inside it, and starts further left
	if outer.Rects[0].X >= inner.Rects[0].X {
		t.Errorf("the outer outline (x %v) is not outside the inner one (x %v)", outer.Rects[0].X, inner.Rects[0].X)
	}
	for _, r := range outer.Rects {
		if r.X+r.Width > 550 {
			t.Errorf("the outline reaches the card of another model: %+v", r)
		}
	}
}

// The model's own outline is one rectangle round its cards (with context), a model above is one of its own beside it, and
// a name with the separator in it changes nothing: only the origins say where a card is.
func TestOutlinesOfTheModelAndTheModelsAbove(t *testing.T) {
	l := Layout{Nodes: []PositionedNode{
		at("~up|m|x", 0, 0), at("~up|m|y", 200, 0), at("a|b", 100, 100), at("c", 100, 200), at("a|b|d", 100, 300),
	}}
	origins := []Origin{
		{"~up|m|x", KindParent, "~up|m"}, {"~up|m|y", KindParent, "~up|m"}, {"a|b", KindOwn, ""}, {"c", KindOwn, ""},
		{"a|b|d", KindNested, "a|b"},
	}
	list := Outlines(l, origins, testOptions, true)
	if got, want := keysOf(list), []string{"", "a|b", "~up|m"}; !slices.Equal(got, want) {
		t.Fatalf("outlines = %v, want %v", got, want)
	}
	ownOutline := list[0]
	if !slices.Equal(ownOutline.Members, []string{"a|b", "c"}) {
		t.Errorf("own members = %v", ownOutline.Members)
	}
	if len(ownOutline.Rects) != 1 {
		t.Fatalf("own outline = %+v, want one rectangle", ownOutline.Rects)
	}
	// 100 wide cards, padded 24 at the sides, 16 above and below the rows (y 100 to 200)
	want := Rect{100 - 50 - 24, 100 - 20 - 16, 100 + 48, 100 + 40 + 32}
	if r := ownOutline.Rects[0]; r != want {
		t.Errorf("own rectangle = %+v, want %+v", r, want)
	}
	if up := list[2]; !slices.Equal(up.Members, []string{"~up|m|x", "~up|m|y"}) {
		t.Errorf("models above members = %v", up.Members)
	}
}

// An outline keeps its row shape where its box would cut a card of another model.
func TestOutlinesKeepTheRowShapeAroundAnotherModel(t *testing.T) {
	l := Layout{Nodes: []PositionedNode{at("p", 0, 0), at("p|a", 0, 100), at("p|c", 400, 200), at("q", 200, 100)}}
	origins := []Origin{{"p", KindOwn, ""}, {"p|a", KindNested, "p"}, {"p|c", KindNested, "p"}, {"q", KindOwn, ""}}
	list := Outlines(l, origins, testOptions, false)
	if len(list) != 1 || len(list[0].Rects) < 2 {
		t.Fatalf("outlines = %+v, want one that is not a plain box", list)
	}
	// q sits in the row of p|a, inside the box round p|a and p|c: no rectangle of the outline covers it
	for _, r := range list[0].Rects {
		if meets(r, Rect{150, 80, 100, 40}) {
			t.Errorf("rectangle %+v covers the card of another model", r)
		}
	}
}

// The panel's request carries the origins, the reply the outlines.
func TestAnswerHasTheOutlines(t *testing.T) {
	req := `{"nodes":[{"id":"root","title":"Root","state":"Healthy"},{"id":"a|b","title":"AB","state":"Healthy"},` +
		`{"id":"a|b|c","title":"C","state":"Healthy"}],"edges":[{"source":"root","target":"a|b"},{"source":"a|b","target":"a|b|c"}],` +
		`"contextRows":true,"origins":[{"id":"root","kind":"own","parentKey":""},{"id":"a|b","kind":"own","parentKey":""},` +
		`{"id":"a|b|c","kind":"nested","parentKey":"a|b"}]}`
	var r Request
	if err := json.Unmarshal([]byte(req), &r); err != nil {
		t.Fatal(err)
	}
	reply, err := Answer(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := keysOf(reply.Outlines), []string{"", "a|b"}; !slices.Equal(got, want) {
		t.Fatalf("outlines = %v, want %v", got, want)
	}
	out, _ := json.Marshal(reply.Outlines[1])
	var back struct {
		Key     string
		Polygon [][2]float64
	}
	if err := json.Unmarshal(out, &back); err != nil || len(back.Polygon) < 4 || back.Polygon[0] == back.Polygon[1] {
		t.Errorf("json = %s (%v)", out, err)
	}
	// each outline is tied to its group by key
	if len(reply.Groups) != 2 || reply.Groups[0].Key != "" || reply.Groups[1].Key != "a|b" || reply.Groups[1].Kind != KindNested ||
		!slices.Equal(reply.Groups[1].Members, []string{"a|b|c"}) || !slices.Equal(reply.Groups[1].Openers, []string{"a|b"}) {
		t.Errorf("groups = %+v", reply.Groups)
	}
	// without origins there are none
	r.Origins = nil
	if reply, _ = Answer(context.Background(), r); len(reply.Outlines) != 0 {
		t.Errorf("outlines without origins: %v", reply.Outlines)
	}
}
