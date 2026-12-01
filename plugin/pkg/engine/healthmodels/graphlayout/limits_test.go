package graphlayout

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestTooLargeGraphIsRefused(t *testing.T) {
	var nodes []Node
	for i := 0; i <= MaxNodes; i++ {
		nodes = append(nodes, Node{ID: fmt.Sprint(i), Title: "n", State: "Healthy"})
	}
	_, err := GraphContext(context.Background(), nodes, nil, PanelOptions())
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("%d entities: %v, want ErrTooLarge", len(nodes), err)
	}
	if _, err := Answer(context.Background(), Request{Nodes: nodes[:2], Edges: make([]Edge, MaxEdges+1)}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("%d links: %v, want ErrTooLarge", MaxEdges+1, err)
	}
	if err := CheckSize(nodes[:MaxNodes], nil); err != nil {
		t.Errorf("%d entities: %v, want none", MaxNodes, err)
	}
}

func TestCanceledLayoutStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	l, err := GraphContext(ctx, nodesOf("a", "b"), edgesOf("a", "b"), PanelOptions())
	if !errors.Is(err, context.Canceled) || len(l.Nodes) != 0 {
		t.Errorf("GraphContext = %d nodes, %v; want context.Canceled", len(l.Nodes), err)
	}
	if _, err := Answer(ctx, Request{Nodes: nodesOf("a", "b"), Edges: edgesOf("a", "b")}); !errors.Is(err, context.Canceled) {
		t.Errorf("Answer = %v; want context.Canceled", err)
	}
}
