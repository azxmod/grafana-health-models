package layoutscore

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// rawFrame is a frame of a /api/ds/query answer: columns by field name.
type rawFrame struct {
	Schema struct {
		Name   string `json:"name"`
		Fields []struct {
			Name string `json:"name"`
		} `json:"fields"`
	} `json:"schema"`
	Data struct {
		Values []json.RawMessage `json:"values"`
	} `json:"data"`
}

// columns reads a frame's columns as text (a number or null is "").
func (f rawFrame) columns() (map[string][]string, int) {
	out := map[string][]string{}
	rows := 0
	for i, fld := range f.Schema.Fields {
		if i >= len(f.Data.Values) {
			break
		}
		var col []any
		if json.Unmarshal(f.Data.Values[i], &col) != nil {
			continue
		}
		s := make([]string, len(col))
		for j, v := range col {
			if str, ok := v.(string); ok {
				s[j] = str
			}
		}
		out[fld.Name] = s
		rows = max(rows, len(s))
	}
	return out, rows
}

// Anonymize turns the answer of a graph query (the body of POST /api/ds/query, refId A) into a fixture with neutral
// names, deterministically: the same answer gives the same fixture. ownLabel is the text of the model's own label (only
// its length is kept). Cards are named by position (root, e1..., n1... for nested models' cards, p1... for the models
// above's), the groups' keys by position (their opening card's neutral ID, up1 for the models above). Titles and labels
// keep their length; a title's first three letters say its rank in the root collation, so the order the layout gives a
// row is the original's.
func Anonymize(raw []byte, name, view, ownLabel string) (Fixture, error) {
	var resp struct {
		Results map[string]struct {
			Error  string     `json:"error"`
			Frames []rawFrame `json:"frames"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return Fixture{}, err
	}
	res, ok := resp.Results["A"]
	if !ok || res.Error != "" {
		return Fixture{}, errors.New("no result A in the answer, or it has an error")
	}
	var nodes, edges map[string][]string
	var nRows, eRows int
	for _, f := range res.Frames {
		switch f.Schema.Name {
		case "nodes":
			nodes, nRows = f.columns()
		case "edges":
			edges, eRows = f.columns()
		}
	}
	if nRows == 0 {
		return Fixture{}, errors.New("no nodes frame")
	}
	if view == ViewPage {
		nodes, nRows, edges, eRows = firstRowBelow(nodes, nRows, edges, eRows)
	}
	col := func(m map[string][]string, k string, i int) string {
		if i < len(m[k]) {
			return m[k][i]
		}
		return ""
	}

	// rank codes for the titles
	var uniq []string
	for i := 0; i < nRows; i++ {
		if t := col(nodes, "title", i); !slices.Contains(uniq, t) {
			uniq = append(uniq, t)
		}
	}
	c := collate.New(language.Und)
	slices.SortStableFunc(uniq, func(a, b string) int { return c.CompareString(a, b) })
	rank := map[string]int{}
	for i, t := range uniq {
		rank[t] = i
	}

	// the root is the first own card no link points to
	hasParent := map[string]bool{}
	for i := 0; i < eRows; i++ {
		hasParent[col(edges, "target", i)] = true
	}
	ids := map[string]string{}
	var counts = map[string]int{}
	rootDone := false
	for i := 0; i < nRows; i++ {
		id, kind := col(nodes, "id", i), col(nodes, "kind", i)
		switch {
		case isOwn(kind) && !rootDone && !hasParent[id]:
			rootDone = true
			ids[id] = "root"
		case isOwn(kind):
			counts["e"]++
			ids[id] = fmt.Sprintf("e%d", counts["e"])
		case kind == "parent":
			counts["p"]++
			ids[id] = fmt.Sprintf("p%d", counts["p"])
		default:
			counts["n"]++
			ids[id] = fmt.Sprintf("n%d", counts["n"])
		}
	}
	keys := map[string]string{}
	models := map[string]string{}
	f := Fixture{Name: name, View: view}
	if ownLabel != "" {
		f.OwnLabel = neutralLabel("m0", ownLabel)
	}
	for i := 0; i < nRows; i++ {
		id, kind, pk := col(nodes, "id", i), col(nodes, "kind", i), col(nodes, "parentKey", i)
		n := FixtureNode{ID: ids[id], Title: neutralTitle(col(nodes, "title", i), rank[col(nodes, "title", i)]), State: col(nodes, "state", i), Kind: kind}
		if n.Kind == "" {
			n.Kind = "own"
		}
		if pk != "" {
			if to, ok := ids[pk]; ok && kind != "parent" {
				n.ParentKey = to
			} else {
				if _, ok := keys[pk]; !ok {
					keys[pk] = fmt.Sprintf("up%d", len(keys)+1)
				}
				n.ParentKey = keys[pk]
			}
		}
		if m := col(nodes, "model", i); m != "" {
			if _, ok := models[m]; !ok {
				models[m] = neutralLabel(fmt.Sprintf("m%d", len(models)+1), m)
			}
			n.Model = models[m]
		}
		f.Nodes = append(f.Nodes, n)
	}
	for i := 0; i < eRows; i++ {
		s, t := ids[col(edges, "source", i)], ids[col(edges, "target", i)]
		if s != "" && t != "" {
			f.Edges = append(f.Edges, [2]string{s, t})
		}
	}
	return f, nil
}

// neutralTitle is a title of the same length (in letters) as the original: its rank as three letters, then filler.
func neutralTitle(orig string, rank int) string {
	n := utf8.RuneCountInString(orig)
	code := []byte{byte('a' + rank/676%26), byte('a' + rank/26%26), byte('a' + rank%26)}
	var b strings.Builder
	for i := 0; i < n; i++ {
		switch {
		case i < 3:
			b.WriteByte(code[i])
		case i == 3:
			b.WriteByte(' ')
		default:
			b.WriteByte('o')
		}
	}
	return b.String()
}

// neutralLabel is a label of the same length as the original: its short name, then filler.
func neutralLabel(short, orig string) string {
	n := utf8.RuneCountInString(orig)
	s := short
	for len(s) < n {
		s += "x"
	}
	return s[:max(n, 1)]
}

// firstRowBelow is the cut the model page makes of its graph (src/pages/Models/graphData.ts firstRowBelow): of the cards of
// the nested models only those a card of the model itself points to stay, with the models above; what is deeper goes, with the
// links that reach it. The page asks the graph with "expandNested": "all", "nestingDepth": "1", "parents": true. No view
// sends the nested models of every depth together with the context rows.
func firstRowBelow(nodes map[string][]string, nRows int, edges map[string][]string, eRows int) (map[string][]string, int, map[string][]string, int) {
	at := func(m map[string][]string, k string, i int) string {
		if i < len(m[k]) {
			return m[k][i]
		}
		return ""
	}
	own := map[string]bool{}
	for i := 0; i < nRows; i++ {
		if isOwn(at(nodes, "kind", i)) {
			own[at(nodes, "id", i)] = true
		}
	}
	fromOwn := map[string]bool{}
	for i := 0; i < eRows; i++ {
		if own[at(edges, "source", i)] {
			fromOwn[at(edges, "target", i)] = true
		}
	}
	keep := map[string]bool{}
	var keepRows []int
	for i := 0; i < nRows; i++ {
		id := at(nodes, "id", i)
		if own[id] || at(nodes, "kind", i) == "parent" || fromOwn[id] {
			keep[id] = true
			keepRows = append(keepRows, i)
		}
	}
	sub := func(m map[string][]string, rows []int) map[string][]string {
		out := map[string][]string{}
		for k, col := range m {
			for _, i := range rows {
				if i < len(col) {
					out[k] = append(out[k], col[i])
				}
			}
		}
		return out
	}
	var keepEdges []int
	for i := 0; i < eRows; i++ {
		if keep[at(edges, "source", i)] && keep[at(edges, "target", i)] {
			keepEdges = append(keepEdges, i)
		}
	}
	return sub(nodes, keepRows), len(keepRows), sub(edges, keepEdges), len(keepEdges)
}
