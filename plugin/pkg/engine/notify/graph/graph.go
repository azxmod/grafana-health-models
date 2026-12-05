package graph

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"
)

// GraphNode and GraphEdge are the rows of the datasource's graph query (pkg/datasource/graph frames_graph.go
// graphFrames) the app uses (the watcher here, the windows' scope in features/maintenance); IssueState is the
// worst state of the entity's own failing signals, "" without any.
type GraphNode struct {
	ID, Title, State, NestedModel, NestedModelName, NestedEntity, IssueState string
	// Issues are the entity's own failing signals, one "name: result (thresholds)" per line, the worst first
	Issues string
	// Model and ModelID are the nested model an entity of an expanded graph (ReadFailing) belongs to, "" for the model
	// asked for; Description is the entity's own description for its state, "" without
	Model, ModelID, Description string
	// Kind says where the card comes from (own, nested or parent) and ParentKey the card that opened the nested model it is
	// in: the layout groups cards by them, never by reading the ID
	Kind, ParentKey string
	// Folded is the card that stands for the cards of a row that didn't fit (EntityView): its Title says how many
	Folded bool
	// Name is the entity's own name in its model, "" for a "+N more" card
	Name string
	// What the card draws (the graph panel's NodeCard): the impact (Limited, Suppressed), the model's icon kind, the
	// resource type and its catalog icon
	Subtitle, Icon, ResourceType, TypeIcon string
	// SharedWith is the key of the card that holds the full copy of the nested model this card nests, "" for none: the
	// card is left closed and the image draws a "Nested" mark. SharedBy is, on the card that holds the full copy, the keys
	// of the closed cards that nest the same model, one per line: the image draws a "Shared" mark
	SharedWith, SharedBy string
	// Folds is the key of the nested entity this card stands for (a nesting entity with nothing of its own, drawn as one card
	// with what it nests: the card shows that entity's resource and, as Shows, its name, with Title, the nesting entity's own,
	// under it), "" for none; Shows is "" when it is the title
	Folds, Shows string
	// SignalError is the first error text of the entity's signals, "" for none: the card draws a marker, not the text
	SignalError string
	// Alerts fired in the range and how many are still active, the end of the maintenance window the entity is in (ms,
	// 0: none), the seconds its objective leaves out for maintenance
	Alerts, ActiveAlerts, Maintenance, LeftOut float64
	// Objective and Achieved are the health objective and the share of the range the entity was healthy, in percent;
	// nil: none
	Objective, Achieved *float64
	// Commitment: the entity is a commitment (the Following filter "commitments only")
	Commitment bool
	// Drawn is the rest of what the graph's card shows, as one text to compare (graphKey): the subtitle, icon and
	// type, the alert badges (fired in the range, still active), the failing signals, the objective and achieved
	// figures and the maintenance mark
	Drawn string
}

type GraphEdge struct{ Source, Target string }

// Querier runs one query of the graph (the datasource's graph query in the plugin: Grafana's query API as the app's service
// account) over the time range from, to ("now-1h", or epoch milliseconds) and returns its frames.
type Querier interface {
	QueryFramesBetween(ctx context.Context, query map[string]any, from, to string) ([]frames.Frame, error)
}

// ModelGraph reads models' graphs through q.
func ModelGraph(q Querier) GraphReader {
	return func(ctx context.Context, modelID string) ([]GraphNode, []GraphEdge, error) {
		return readModel(ctx, q, modelID)
	}
}

func readModel(ctx context.Context, q Querier, modelID string) ([]GraphNode, []GraphEdge, error) {
	return readGraph(ctx, q, map[string]any{"queryType": "graph", "modelId": modelID})
}

// ReadModel reads the model's own graph, the nested models left closed: what a look at one entity's state needs (cheap, and
// the same in every source).
func ReadModel(ctx context.Context, q Querier, modelID string) ([]GraphNode, []GraphEdge, error) {
	return readModel(ctx, q, modelID)
}

// ReadFailing reads the model's graph with the nested models opened along the failing path below entity ("": the
// whole model): the graph query with expandNested (healthmodels.ExpandNested).
func ReadFailing(ctx context.Context, q Querier, modelID, entity string) ([]GraphNode, []GraphEdge, error) {
	return readGraph(ctx, q, map[string]any{"queryType": "graph", "modelId": modelID, "entity": entity, "expandNested": "failing"})
}

// ReadOwnImage is the model's own graph (no nested models opened) over the last 24 hours, as ReadImage reads it.
func ReadOwnImage(ctx context.Context, q Querier, modelID string, fresh bool) ([]GraphNode, []GraphEdge, error) {
	return readImageGraph(ctx, q, map[string]any{"queryType": "graph", "modelId": modelID}, fresh)
}

// ReadImage is ReadFailing, with the entities of other models that depend on a non-commitment entity (EntityView cuts the
// graph to the image), over the last 24 hours, the range the card images show (the alerts fired, the objectives'
// achieved figures). fresh reads the states from the source now, for a firing alert's image: the poll's stored ones
// can be a minute older than the alert. A fresh read that fails (throttled, timed out, the source unreachable) is made
// again from the stored states, so the card still gets its image and thread.
func ReadImage(ctx context.Context, q Querier, modelID, entity string, fresh bool) ([]GraphNode, []GraphEdge, error) {
	return readImageGraph(ctx, q, map[string]any{"queryType": "graph", "modelId": modelID, "entity": entity, "expandNested": "failing", "dependents": true}, fresh)
}

func readImageGraph(ctx context.Context, q Querier, query map[string]any, fresh bool) ([]GraphNode, []GraphEdge, error) {
	if fresh {
		f := maps.Clone(query)
		f["fresh"] = true
		nodes, edges, err := readGraphBetween(ctx, q, f, "now-24h", "now")
		if err == nil || ctx.Err() != nil {
			return nodes, edges, err
		}
		slog.Warn("A fresh read of the graph failed; reading the stored states", "error", err)
	}
	return readGraphBetween(ctx, q, query, "now-24h", "now")
}

func readGraph(ctx context.Context, q Querier, query map[string]any) ([]GraphNode, []GraphEdge, error) {
	return readGraphBetween(ctx, q, query, "now-1h", "now")
}

func readGraphBetween(ctx context.Context, q Querier, query map[string]any, from, to string) ([]GraphNode, []GraphEdge, error) {
	list, err := q.QueryFramesBetween(ctx, query, from, to)
	if err != nil {
		return nil, nil, fmt.Errorf("graph query: %w", err)
	}
	var nodes []GraphNode
	var edges []GraphEdge
	for _, f := range list {
		switch f.Name {
		case "nodes":
			for i := range f.Cols["id"] {
				nodes = append(nodes, GraphNode{ID: f.Str("id", i), Title: f.Str("title", i), State: f.Str("state", i),
					NestedModel: f.Str("nestedModel", i), NestedModelName: f.Str("nestedModelName", i), NestedEntity: f.Str("nestedEntity", i),
					IssueState: f.Str("issueState", i), Issues: f.Str("issues", i), Model: f.Str("model", i), ModelID: f.Str("modelId", i), Kind: f.Str("kind", i), ParentKey: f.Str("parentKey", i), Name: f.Str("name", i),
					Description: f.Str("description", i), Commitment: f.Bool("commitment", i), Drawn: drawn(f, i),
					Subtitle: f.Str("subtitle", i), Icon: f.Str("icon", i), ResourceType: f.Str("resourceType", i), TypeIcon: f.Str("typeIcon", i),
					Alerts: f.Number("alerts", i), ActiveAlerts: f.Number("activeAlerts", i), Maintenance: f.Number("maintenance", i),
					LeftOut: f.Number("leftOut", i), SignalError: f.Str("signalError", i), SharedWith: f.Str("sharedWith", i), SharedBy: f.Str("sharedBy", i), Folds: f.Str("folds", i), Shows: f.Str("shows", i), Objective: f.Ptr("objective", i), Achieved: f.Ptr("achieved", i)})
			}
		case "edges":
			for i := range f.Cols["source"] {
				edges = append(edges, GraphEdge{Source: f.Str("source", i), Target: f.Str("target", i)})
			}
		}
	}
	return nodes, edges, nil
}

// drawnFields are the nodes' columns the graph's cards draw besides id, title and state.
var drawnFields = []string{"subtitle", "icon", "alerts", "activeAlerts", "objective", "achieved", "issues", "maintenance", "leftOut", "resourceType", "typeIcon", "signalError", "sharedWith", "sharedBy", "folds", "shows"}

func drawn(f frames.Frame, i int) string {
	parts := make([]string, len(drawnFields))
	for k, name := range drawnFields {
		parts[k] = f.Cell(name, i)
	}
	return strings.Join(parts, "\x1f")
}

// GraphReader reads one model's graph (ModelGraph).
type GraphReader func(ctx context.Context, modelID string) ([]GraphNode, []GraphEdge, error)
