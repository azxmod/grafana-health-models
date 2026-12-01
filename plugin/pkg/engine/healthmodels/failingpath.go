package healthmodels

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
)

// DefaultNestingDepth is how many levels of nested models ExpandNested opens along a failing path unless the
// nestingDepth setting or the query says another number (NestingDepthMax at most); a failing nested model
// below that is one "+N more" card.
const (
	DefaultNestingDepth = 4
	NestingDepthMax     = 10
)

// ClampNestingDepth is depth, 1 to NestingDepthMax; the default for 0 or less (not set).
func ClampNestingDepth(depth int) int {
	if depth <= 0 {
		return DefaultNestingDepth
	}
	return min(depth, NestingDepthMax)
}

// ParseNestingDepth reads the nestingDepth setting (a number, or text as provisioning sends it): a whole number from 1
// to NestingDepthMax, else 0 (not set).
func ParseNestingDepth(raw []byte) int {
	n, err := strconv.Atoi(strings.Trim(string(raw), `" `))
	if err != nil || n < 1 || n > NestingDepthMax {
		return 0
	}
	return n
}

// Expander is what ExpandNested reads: models' entities and relationships, the model an entity nests (Nester) and
// the name of a model (Sources).
type Expander interface {
	Entities(ctx context.Context, modelID string) ([]Entity, error)
	Relationships(ctx context.Context, modelID string) ([]Relationship, error)
	// NestedModel is the model e (an entity of modelID) nests and the entity of it that e references, "" for its
	// root; "" when e nests none.
	NestedModel(modelID string, e Entity) (id, entity string)
	ModelName(modelID string) string
}

// ExpandedEntity is an entity of a nested model that ExpandNested opened under a nesting entity.
type ExpandedEntity struct {
	// Key identifies it in the expanded graph: EntityKey of the nesting entity's key and the entity's name, so the
	// same nested model opened twice has distinct entities.
	Key string
	// Depth is how many nested models deep it is (1 for the first level); Top is the key of the entity of the model
	// asked for that its chain starts at.
	Depth int
	Top   string
	// Parent is the key of the nesting entity it was opened under (the entity of the model asked for, or an ExpandedEntity's Key): the
	// entities of one nested model share it, which is how a graph frames them.
	Parent string
	// ModelID is the nested model it belongs to; Entity is it as that model's source has it (Name unprefixed).
	ModelID string
	Entity  Entity
	// More is set for the "+N more" placeholder (Entity is empty): N failing entities of a nested model that wasn't
	// opened because of the depth limit (with all: N entities, left closed by MaxExpandedEntities).
	More int
}

// ExpandedEdge is a parent to child edge of the expansion, by key; the parent of a nested model's first level is the
// nesting entity, whose key is its name in the model asked for or one of ExpandedEntity's.
type ExpandedEdge struct{ Source, Target string }

// Expansion is what lies below a model's failing nesting entities: the entities and edges to add to the model's own
// graph. Empty when no nesting entity fails.
type Expansion struct {
	Entities []ExpandedEntity
	Edges    []ExpandedEdge
	// Shared maps the key of a nesting entity that was left closed to the key of the nesting entity that holds the full
	// copy of the same nested model: a model nested in several places is opened once, at the first place in the walk's
	// order (the shallowest level, then the order of the entities), and the other places point to it.
	Shared map[string]string
}

// Failing is whether a state is one that fails the entity above it: Degraded or Unhealthy.
func Failing(state string) bool { return state == "Degraded" || state == "Unhealthy" }

// ExpandNested follows the nesting from the entities of rootModel below focus ("": every entity) down every
// Degraded or Unhealthy nesting entity (the failing path), to the deepest ones. A nested model opens in place of its
// nesting entity: the children of the entity it references (its root by default) become the nesting entity's. Inside
// a nested model the failing entities and what they depend on are opened; a healthy entity next to them is one card,
// without what's below it. Healthy nesting entities stay closed. With all, every nesting entity opens and shows every
// entity of its model, healthy or not, at every depth (no "+N more").
//
// A model nested in several places (the same model and entity) opens at the first one the walk meets, level by level
// and, within a level, nearest the focus (else the root) first, so the shallowest place gets it, and with a focus the
// place of the alerted entity; the others are left closed and listed in
// Expansion.Shared. Every place of the failing path shows the same entities, so none is lost.
//
// A model nested in itself, directly or further down, is not opened again; nesting deeper than depth (ClampNestingDepth) levels is
// one "+N more" card; a nested model that can't be read is left closed.
func ExpandNested(ctx context.Context, x Expander, rootModel, focus string, depth int, all bool) (Expansion, error) {
	entities, err := x.Entities(ctx, rootModel)
	if err != nil {
		return Expansion{}, err
	}
	rels, err := x.Relationships(ctx, rootModel)
	if err != nil {
		return Expansion{}, err
	}
	w := walker{x: x, depth: ClampNestingDepth(depth), all: all, used: map[string]bool{}, opened: map[string]string{}}
	for _, e := range entities {
		w.used[e.Name] = true // the model's own entities are keyed by their names
	}
	if all {
		// every level opens; a model nested in itself is still not opened again (chain)
		w.depth = math.MaxInt
	}
	scope := entities
	if focus != "" {
		below := descendants(rels, focus)
		scope = slices.DeleteFunc(slices.Clone(entities), func(e Entity) bool { return !below[e.Name] })
	}
	// The first level opens nearest the focus (else the root) first, so a model nested in several places gets its full
	// copy where the alert is
	from := cmp.Or(focus, RootEntity(entities, rels, x.ModelName(rootModel)))
	w.open(ctx, rootModel, nil, byDistance(scope, rels, from), []string{strings.ToLower(rootModel)})
	return w.out, nil
}

// byDistance is entities ordered by how many links they are below from (from first, unreachable ones last), the list's
// order within a distance.
func byDistance(entities []Entity, rels []Relationship, from string) []Entity {
	children := childrenOf(rels)
	dist := map[string]int{from: 0}
	for queue := []string{from}; len(queue) > 0; queue = queue[1:] {
		for _, c := range children[queue[0]] {
			if _, ok := dist[c]; !ok {
				dist[c] = dist[queue[0]] + 1
				queue = append(queue, c)
			}
		}
	}
	at := func(e Entity) int {
		if d, ok := dist[e.Name]; ok {
			return d
		}
		return math.MaxInt
	}
	out := slices.Clone(entities)
	slices.SortStableFunc(out, func(a, b Entity) int { return cmp.Compare(at(a), at(b)) })
	return out
}

type walker struct {
	x     Expander
	depth int
	all   bool
	out   Expansion
	queue []level
	// used are the keys given so far, and the names of the model's own entities (their keys): a key is never given twice
	used map[string]bool
	// opened is the key of the nesting entity each nested model (and entity of it) was opened under
	opened map[string]string
}

// entityKey is the key of the entity name in the nested model opened under the card with key parent: EntityKey, with a
// longer run of separators when that key is taken (the model's own entity "a|b" and the entity b of the model that the
// entity a nests would both be "a|b"): "a||b". ResolveKey tries every run of separators, so each key leads to its entity.
func (w *walker) entityKey(parent, name string) string {
	for sep := PathSeparator; ; sep += PathSeparator {
		if k := parent + sep + name; !w.used[k] {
			w.used[k] = true
			return k
		}
	}
}

// level is entities of modelID, with their keys (keyOf, by name; nil: the model asked for, whose entities are keyed by
// their names), whose nesting entities are still to open; chain is the models above, lowercase.
type level struct {
	modelID string
	keyOf   map[string]string
	scope   []Entity
	chain   []string
	// top is the key of the entity of the model asked for this level hangs from ("" at the first level)
	top string
}

// open opens the nesting entities of scope level by level, so the room left runs out in the deepest levels first.
func (w *walker) open(ctx context.Context, modelID string, keyOf map[string]string, scope []Entity, chain []string) {
	w.queue = []level{{modelID, keyOf, scope, chain, ""}}
	for len(w.queue) > 0 {
		l := w.queue[0]
		w.queue = w.queue[1:]
		w.openLevel(ctx, l)
	}
}

func (w *walker) openLevel(ctx context.Context, l level) {
	modelID, scope, chain := l.modelID, l.scope, l.chain
	for _, e := range scope {
		if !w.all && !Failing(e.Properties.HealthState) {
			continue
		}
		nested, ref := w.x.NestedModel(modelID, e)
		if nested == "" || slices.Contains(chain, strings.ToLower(nested)) {
			continue
		}
		key := e.Name
		if l.keyOf != nil {
			key = l.keyOf[e.Name]
		}
		top := cmp.Or(l.top, key)
		entities, err := w.x.Entities(ctx, nested)
		if err != nil {
			continue
		}
		rels, err := w.x.Relationships(ctx, nested)
		if err != nil {
			continue
		}
		// The nested model's root takes the nesting entity's place (its children become the nesting entity's); a
		// referenced entity below the root is a card under the nesting entity
		root := RootEntity(entities, rels, w.x.ModelName(nested))
		start := cmp.Or(ref, root)
		merged := start == root
		share := strings.ToLower(nested) + PathSeparator + start
		if first, ok := w.opened[share]; ok {
			if w.out.Shared == nil {
				w.out.Shared = map[string]string{}
			}
			w.out.Shared[key] = first
			continue
		}
		shown := failingPath(entities, rels, start, w.all)
		if len(chain) > w.depth || len(w.out.Entities)+len(shown.order) > MaxExpandedEntities ||
			len(w.out.Edges)+len(shown.edges)+1 > MaxExpandedEdges {
			n := countFailing(entities)
			if w.all {
				n = len(shown.order)
			}
			if n > 0 {
				w.opened[share] = key // later places are shared with this one, so the keys stay the same between reads
				w.out.Entities = append(w.out.Entities, ExpandedEntity{Key: MoreKey(key), Parent: key, Top: top, Depth: len(chain), ModelID: nested, More: n})
				w.out.Edges = append(w.out.Edges, ExpandedEdge{key, MoreKey(key)})
			}
			continue
		}
		w.opened[share] = key
		byName := map[string]Entity{}
		for _, e := range entities {
			byName[e.Name] = e
		}
		keys := map[string]string{}
		keyOf := func(name string) string {
			if k, ok := keys[name]; ok {
				return k
			}
			keys[name] = w.entityKey(key, name)
			return keys[name]
		}
		var inside []Entity
		for _, name := range shown.order {
			if name == start && merged {
				continue
			}
			inside = append(inside, byName[name])
			w.out.Entities = append(w.out.Entities, ExpandedEntity{Key: keyOf(name), Parent: key, Top: top, Depth: len(chain), ModelID: nested, Entity: byName[name]})
		}
		if !merged {
			w.out.Edges = append(w.out.Edges, ExpandedEdge{key, keyOf(start)})
		}
		for _, edge := range shown.edges {
			source := key
			if edge[0] != start || !merged {
				source = keyOf(edge[0])
			}
			w.out.Edges = append(w.out.Edges, ExpandedEdge{source, keyOf(edge[1])})
		}
		w.queue = append(w.queue, level{nested, keys, inside, append(slices.Clone(chain), strings.ToLower(nested)), top})
	}
}

func countFailing(entities []Entity) int {
	n := 0
	for _, e := range entities {
		if Failing(e.Properties.HealthState) {
			n++
		}
	}
	return n
}

// descendants is entity and every entity below it.
func descendants(rels []Relationship, entity string) map[string]bool {
	children := childrenOf(rels)
	seen := map[string]bool{entity: true}
	for queue := []string{entity}; len(queue) > 0; queue = queue[1:] {
		for _, c := range children[queue[0]] {
			if !seen[c] {
				seen[c] = true
				queue = append(queue, c)
			}
		}
	}
	return seen
}

func childrenOf(rels []Relationship) map[string][]string {
	children := map[string][]string{}
	for _, r := range rels {
		children[r.Properties.ParentEntityName] = append(children[r.Properties.ParentEntityName], r.Properties.ChildEntityName)
	}
	return children
}

// path is the part of a nested model that is shown: entity names in the order met, and the edges between them.
type path struct {
	order []string
	edges [][2]string
}

// failingPath is what of a nested model below start the failing path shows: start, every entity below it that fails
// or has a failing entity below it, and the children of those (healthy ones, as single cards); with all, every
// entity below start.
func failingPath(entities []Entity, rels []Relationship, start string, all bool) path {
	children := childrenOf(rels)
	state := map[string]string{}
	for _, e := range entities {
		state[e.Name] = e.Properties.HealthState
	}
	bad := map[string]bool{}
	var mark func(name string, seen map[string]bool) bool
	mark = func(name string, seen map[string]bool) bool {
		if v, ok := bad[name]; ok {
			return v
		}
		if seen[name] {
			return false
		}
		seen[name] = true
		b := Failing(state[name])
		for _, c := range children[name] {
			if mark(c, seen) {
				b = true
			}
		}
		bad[name] = b
		return b
	}
	var p path
	shown := map[string]bool{}
	var show func(name string)
	show = func(name string) {
		shown[name] = true
		p.order = append(p.order, name)
		for _, c := range children[name] {
			p.edges = append(p.edges, [2]string{name, c})
			if shown[c] {
				continue
			}
			if all || mark(c, map[string]bool{}) {
				show(c)
			} else {
				shown[c] = true
				p.order = append(p.order, c)
			}
		}
	}
	show(start)
	return p
}

// RootEntity is a model's root entity: the one named after the model (name, as in Azure and custom models), else, of
// the entities that are no other's child, the one with the most entities below it (the first on a tie).
func RootEntity(entities []Entity, rels []Relationship, name string) string {
	child := map[string]bool{}
	for _, r := range rels {
		child[r.Properties.ChildEntityName] = true
	}
	for _, e := range entities {
		if name != "" && e.Name == name {
			return e.Name
		}
	}
	root, most := "", -1
	for _, e := range entities {
		if !child[e.Name] {
			if n := len(descendants(rels, e.Name)); n > most {
				root, most = e.Name, n
			}
		}
	}
	return root
}
