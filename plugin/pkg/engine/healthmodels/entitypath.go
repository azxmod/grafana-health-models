package healthmodels

import "strings"

// PathSeparator joins the names in the key of an entity of an expanded graph: "a|b|name" is the entity name in the
// model nested by b, which is in the model nested by a (ExpandedEntity.Key). The key is an opaque string everywhere
// but ResolveKey, which reads it against the models' entity names: a name may hold the separator.
const PathSeparator = "|"

// moreName is the last part of the key of a "+N more" card. It starts with a character an entity name can't, so
// the key never resolves to an entity.
const moreName = "+more"

// MaxExpandedEntities and MaxExpandedEdges stop ExpandNested's growth, well under graphlayout.MaxNodes and MaxEdges
// (the model's own entities come on top): what would pass them is one "+N more" card.
const (
	MaxExpandedEntities = 600
	MaxExpandedEdges    = 1500
)

// EntityKey is the key of the entity name inside the nested model that the nesting entity with key prefix opened.
func EntityKey(prefix, name string) string { return prefix + PathSeparator + name }

// MoreKey is the key of the "+N more" card of the nested model that the nesting entity with key opened.
func MoreKey(key string) string { return EntityKey(key, moreName) }

// ResolveKey finds the entity a key stands for, as the model it is in and its name. A key is read against the models'
// own entity names, never split by itself, so a name that holds the separator works at any level: at each model the
// whole rest is tried as one of its entities (its own entity wins), then each split of the rest at a separator, the
// longest prefix first, whose prefix is an entity of the model that nests a model; the rest is resolved in that model.
// The separator between a nesting entity and what is in its model is a run of bars: one, or more where one would give two
// entities the same key (ExpandNested lengthens it for the later one). The last part is the entity's name, left for the
// query that asks for it to find or not. look says, for an entity name of a model, whether it exists and the model it
// nests ("" for none); fresh, when there is one, is asked for a nesting entity that look does not know (a source that lists
// from a snapshot may lack one added since).
func ResolveKey(model, key string, look, fresh func(model, name string) (exists bool, nested string)) (inModel, name string, ok bool) {
	if key == moreName {
		return "", "", false
	}
	if !strings.Contains(key, PathSeparator) {
		return model, key, true
	}
	if exists, _ := look(model, key); exists {
		return model, key, true
	}
	for i := len(key) - 1; i > 0; i-- {
		if !strings.HasPrefix(key[i:], PathSeparator) {
			continue
		}
		exists, nested := look(model, key[:i])
		if !exists && fresh != nil {
			exists, nested = fresh(model, key[:i])
		}
		if !exists || nested == "" {
			continue
		}
		// the separator is a run of bars, the shortest first (a longer one keeps keys apart, see ExpandNested)
		for end := i + len(PathSeparator); end < len(key); end += len(PathSeparator) {
			if m, n, ok := ResolveKey(nested, key[end:], look, fresh); ok {
				return m, n, true
			}
			if !strings.HasPrefix(key[end:], PathSeparator) {
				break
			}
		}
	}
	return "", "", false
}

// IsMoreKey is whether key is the key of a "+N more" card (it stands for no entity).
func IsMoreKey(key string) bool { return strings.HasSuffix(key, PathSeparator+moreName) }
