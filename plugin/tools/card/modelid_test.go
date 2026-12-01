package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// The model list has numbers and booleans beside the name and the ID (usedBy, main): the lookup reads only the two
// strings it needs, and matches the model's own name, not the picker label.
func TestModelIDReadsAFrameWithNumbersAndBooleans(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"results":{"A":{"frames":[{"schema":{"fields":[{"name":"text"},{"name":"value"},{"name":"name"},{"name":"usedBy"},{"name":"main"}]},
			"data":{"values":[["example-shop-payments · in example-shop","example-shop"],["/m/example-shop-payments","/m/example-shop"],["example-shop-payments","example-shop"],[1,0],[false,true]]}}]}}}`))
	}))
	defer srv.Close()
	id, err := modelID(http.DefaultClient, srv.URL, "Basic x", "Example-Shop-Payments")
	if err != nil || id != "/m/example-shop-payments" {
		t.Fatalf("id %q, err %v", id, err)
	}
	if _, err := modelID(http.DefaultClient, srv.URL, "Basic x", "example-shop-payments · in example-shop"); err == nil {
		t.Error("the label is not a name")
	}
}
