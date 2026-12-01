package healthmodels

import "context"

// QueryDatasource is a Grafana datasource a source may chart a signal through: its UID, name and the address it
// reads (URL), as the app reads them from Grafana.
type QueryDatasource struct {
	UID  string `json:"uid"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// PrometheusDatasources lists the Grafana datasources of type Prometheus (the app's resource, read by the datasource).
type PrometheusDatasources interface {
	PrometheusDatasources(ctx context.Context) ([]QueryDatasource, error)
}

// PrometheusUser is a source that charts PromQL signals through a Prometheus datasource of Grafana. fixed maps a
// workspace's resource ID to the UID of the datasource to use, for one the source can't find by its address.
type PrometheusUser interface {
	SetPrometheus(list PrometheusDatasources, fixed map[string]string)
}
