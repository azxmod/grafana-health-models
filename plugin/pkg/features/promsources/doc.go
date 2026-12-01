// Package promsources is the app's resource that lists Grafana's Prometheus datasources (UID, name, address), so the
// datasource can find the one that reads an Azure Monitor workspace (docs/contributing/design/signal-charts.md, PromQL). The
// datasource's service account has no datasources:read of its own; the app's does.
//
// Start here: promsources.go (Register: GET prometheus-datasources).
//
// Must not import: another feature, pkg/app, pkg/datasource, a source.
//
// Invariants: only the datasource's service account may read it (access.DatasourceAccount), because the addresses are
// settings an ordinary viewer can't read; the list holds datasources of type prometheus only, and nothing secret.
package promsources
