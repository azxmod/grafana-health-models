package graphlayout

import (
	"context"
	"encoding/json"
)

// Request is what the graph panel sends to the datasource's layout resource: the graph, as its frames carry it. Only what
// shapes the layout is in it (an entity's ID, title and state, a link's ends); the width of the panel, the focus and
// the zoom are not, they only change how the layout is drawn.
type Request struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
	// ContextRows is the model page's graph: the models above in a row on top, the nested models in one row below
	ContextRows bool `json:"contextRows"`
	// Origins say where each card comes from (own, nested, parent): the layout draws the outlines of the models from them
	Origins []Origin `json:"origins"`
}

// UnmarshalJSON reads the lower case keys the panel sends.
func (n *Node) UnmarshalJSON(b []byte) error {
	var v struct{ ID, Title, State string }
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*n = Node{ID: v.ID, Title: v.Title, State: v.State}
	return nil
}

// UnmarshalJSON reads the lower case keys the panel sends.
func (e *Edge) UnmarshalJSON(b []byte) error {
	var v struct{ Source, Target string }
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*e = Edge{Source: v.Source, Target: v.Target}
	return nil
}

// Reply is the layout the panel draws: where each card goes, how each link runs, and the graph's size, in graph units.
type Reply struct {
	Width  float64     `json:"width"`
	Height float64     `json:"height"`
	Nodes  []ReplyNode `json:"nodes"`
	Edges  []ReplyEdge `json:"edges"`
	// Outlines are the lines round each model's cards (Outlines): the model's own with ContextRows, then each nested model
	// and model above the request's Origins name
	Outlines []Outline `json:"outlines,omitempty"`
	// Groups are the models' groups of cards (NewGroups): which cards each outline holds, by its key, and where each
	// group sits in the others
	Groups []Group `json:"groups,omitempty"`
}

// ReplyNode is a card's center and its row.
type ReplyNode struct {
	ID    string  `json:"id"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Depth int     `json:"depth"`
}

// ReplyEdge is a link: its polyline, and its SVG path with the arcs over the crossings.
type ReplyEdge struct {
	Source string  `json:"source"`
	Target string  `json:"target"`
	Peer   bool    `json:"peer"`
	Points []Point `json:"points"`
	Path   string  `json:"path"`
}

// Answer lays the request's graph out with the panel's measures. A graph over MaxNodes or MaxEdges answers ErrTooLarge, a
// done context its error.
func Answer(ctx context.Context, req Request) (Reply, error) {
	opts := PanelOptions()
	opts.ContextRows = req.ContextRows
	opts.Origins = req.Origins
	l, err := GraphContext(ctx, req.Nodes, req.Edges, opts)
	if err != nil {
		return Reply{}, err
	}
	out := Reply{Width: l.Width, Height: l.Height, Nodes: make([]ReplyNode, len(l.Nodes)), Edges: make([]ReplyEdge, len(l.Edges))}
	for i, n := range l.Nodes {
		out.Nodes[i] = ReplyNode{ID: n.ID, X: n.X, Y: n.Y, Depth: n.Depth}
	}
	for i, e := range l.Edges {
		if err := ctx.Err(); err != nil {
			return Reply{}, err
		}
		out.Edges[i] = ReplyEdge{Source: e.Source, Target: e.Target, Peer: e.Peer, Points: e.Points, Path: LinkPath(l.Edges, i)}
	}
	out.Outlines = Outlines(l, req.Origins, opts, req.ContextRows)
	if len(req.Origins) > 0 {
		// of the laid out cards (de-duplicated), as the outlines' are
		ids := make([]string, len(l.Nodes))
		for i, n := range l.Nodes {
			ids[i] = n.ID
		}
		out.Groups = NewGroups(req.Origins, ids).List()
	}
	return out, nil
}
