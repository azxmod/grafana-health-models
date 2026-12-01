package appdata

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/config"

	"github.com/azxmod/grafana-health-models/pkg/engine/sources/custom"
)

// The datasource's custom source serves a model made through the API, read from the app's resource.
func TestTheDatasourceSourceReadsModelsFromTheApp(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" || r.URL.Path != "/api/plugins/azxmod-healthmodels-app/resources/custom/definitions" {
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"models":[{"name":"shop","rev":3,"definition":{"apiVersion":"healthmodels.azxmod.github.io/v1","kind":"HealthModel","name":"shop","entities":[{"name":"shop"}]}}]}`))
	}))
	t.Cleanup(srv.Close)
	ctx := config.WithGrafanaConfig(context.Background(), config.NewGrafanaCfg(map[string]string{
		backend.AppURL: srv.URL + "/", backend.AppClientSecret: "token"}))
	src := custom.New("")
	src.SetStored(&CustomDefinitions{HTTP: srv.Client()})
	models, err := src.Models(ctx) // the app's address and the token come from the query's context
	if err != nil || len(models) != 1 || models[0].ID != "custom/shop" {
		t.Fatalf("models = %v, %v", models, err)
	}
}
