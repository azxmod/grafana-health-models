package graphlayout

import (
	"cmp"
	"slices"
	"strings"
)

// Group is the cards of one model in the graph, as the cards' origins say: the model's own cards (Kind own, Key ""), the
// cards of a nested model opened below an entity (Kind nested, Key the entity's ID), or those of the models above the
// model (Kind parent, Key the one they share). The layout keeps groups apart, the outlines are drawn round them, and the
// panel asks them which group a card is in; nothing else reads Kind or Parent off the origins.
type Group struct {
	Key  string `json:"key"`
	Kind string `json:"kind"`
	// Openers are the entities that open the group (nested: the entity that nests the model); the models above and the
	// model's own have none.
	Openers []string `json:"openers,omitempty"`
	// Members are the cards in the group, those of the groups inside it too, in the order of the cards
	Members []string `json:"members"`
	// Parent is the key of the group the opener is in: "" for an opener of the model itself and for the groups with none
	Parent string `json:"parent,omitempty"`
	// Depth is how many groups deep the group is: 1 for a nested model opened by an entity of the model, 2 for a model
	// above (it is in the context, which is one level in); the model's own is 0
	Depth int `json:"depth"`

	// below is how many groups are inside this one at the deepest
	below int
}

// aboveLevel is the context's own level in the chain of a model above: not a group, only the level they share.
const aboveLevel = "\x00above"

// Groups are the groups of a graph and which of them each card is in.
type Groups struct {
	list   []Group
	byKey  map[string]int
	chain  map[string][]string // a card's groups, outermost first
	above  map[string]bool     // a card of a model above: one level in the context before its groups
	origin map[string]Origin
}

// NewGroups builds the groups of the cards ids (in their order) from the origins. A card with no origin is the model's
// own. A card of a nested model is in the model the entity that opened it opened (Origin.Parent), which is in the model
// that entity is in, and so on up; a model above is in the context and in its own model. Only the origins say it: an ID
// is never read.
func NewGroups(origins []Origin, ids []string) Groups {
	gs := Groups{byKey: map[string]int{}, chain: map[string][]string{}, above: map[string]bool{}, origin: make(map[string]Origin, len(origins))}
	for _, o := range origins {
		gs.origin[o.ID] = o
	}
	var own []string
	type frame struct {
		Group
		first Origin
	}
	frames := map[string]*frame{}
	var order []string
	for _, id := range ids {
		o, ok := gs.origin[id]
		if !ok || o.isOwn() {
			own = append(own, id)
			continue
		}
		var chain []string
		seen := map[string]bool{}
		for cur := o; !cur.isOwn() && cur.Parent != "" && !seen[cur.ID]; {
			seen[cur.ID] = true
			chain = append([]string{cur.Parent}, chain...)
			if cur.Kind == KindParent {
				gs.above[id] = true
				break
			}
			next, ok := gs.origin[cur.Parent]
			if !ok {
				break
			}
			cur = next
		}
		if len(chain) == 0 {
			continue
		}
		gs.chain[id] = chain
		for i, key := range chain {
			f, ok := frames[key]
			if !ok {
				f = &frame{Group: Group{Key: key}, first: o}
				frames[key] = f
				order = append(order, key)
			}
			f.Members = append(f.Members, id)
			f.below = max(f.below, len(chain)-i-1)
			if len(f.Members) == 1 {
				f.Depth = i + 1
				if o.Kind == KindParent {
					f.Depth = 2
				}
			}
		}
	}
	if len(own) > 0 {
		gs.list = append(gs.list, Group{Key: "", Kind: KindOwn, Members: own})
	}
	var rest []Group
	for _, key := range order {
		f := frames[key]
		f.Kind = KindNested
		if f.first.Kind == KindParent {
			f.Kind = KindParent
		} else {
			f.Openers = []string{key}
			if op, ok := gs.origin[key]; ok && !op.isOwn() {
				f.Parent = op.Parent
			}
		}
		rest = append(rest, f.Group)
	}
	slices.SortStableFunc(rest, func(a, b Group) int { return cmp.Or(cmp.Compare(a.Depth, b.Depth), strings.Compare(a.Key, b.Key)) })
	gs.list = append(gs.list, rest...)
	for i, g := range gs.list {
		gs.byKey[g.Key] = i
	}
	return gs
}

// List is the groups, the model's own first, then the others by depth and key.
func (gs Groups) List() []Group { return gs.list }

// Group is the group with the key.
func (gs Groups) Group(key string) (Group, bool) {
	i, ok := gs.byKey[key]
	if !ok {
		return Group{}, false
	}
	return gs.list[i], true
}

// In is the keys of the groups a card is in, outermost first (none for the model's own cards).
func (gs Groups) In(id string) []string { return gs.chain[id] }

// levels is how many levels in a card is: its groups, and the context a model above is in.
func (gs Groups) levels(id string) []string {
	if gs.above[id] {
		return append([]string{aboveLevel}, gs.chain[id]...)
	}
	return gs.chain[id]
}

// Levels is how many levels in a card is: 0 for the model's own cards.
func (gs Groups) Levels(id string) int { return len(gs.levels(id)) }

// Boundaries is the outlines between two cards: those one is in and the other is not.
func (gs Groups) Boundaries(a, b string) int {
	la, lb := gs.levels(a), gs.levels(b)
	common := 0
	for common < len(la) && common < len(lb) && la[common] == lb[common] {
		common++
	}
	return len(la) + len(lb) - 2*common
}

// Anchor is the entity of the model itself that nests a card of a nested model, however deep the nesting goes.
func (gs Groups) Anchor(id string) (string, bool) {
	cur, ok := gs.origin[id]
	if !ok || cur.Kind != KindNested {
		return "", false
	}
	for seen := 0; cur.Kind == KindNested && seen <= len(gs.origin); seen++ {
		next, ok := gs.origin[cur.Parent]
		if !ok {
			cur = Origin{ID: cur.Parent}
			break
		}
		cur = next
	}
	if cur.Kind == KindNested {
		return "", false
	}
	return cur.ID, true
}
