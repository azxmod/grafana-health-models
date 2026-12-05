package customeval

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
	"github.com/azxmod/grafana-health-models/pkg/platform/grafana"
)

func TestQueryDatasourceSkipsNonNumericFields(t *testing.T) {
	// A table-like frame (the Azure Monitor datasource's, TestData's): a string and a boolean field beside the number
	fake := &fakeAnnotations{reply: `{"results":{"A":{"status":200,"frames":[{"schema":{"fields":[{"type":"time"},{"type":"string"},{"type":"boolean"},{"type":"number"}]},
		"data":{"values":[[1,2],["a","b"],[true,false],[3.5,null]]}}]}}}`}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	c := grafana.NewClient(srv.URL, "t", srv.Client())
	vals, err := queryDatasource(context.Background(), c, healthmodels.DatasourceRef{UID: "x"}, nil, time.Now(), time.Now())
	if err != nil || len(vals) != 1 || vals[0] != 3.5 {
		t.Errorf("values = %v, %v", vals, err)
	}
	// A number field that holds a string is an error, not a silent zero
	fake.reply = `{"results":{"A":{"status":200,"frames":[{"schema":{"fields":[{"type":"time"},{"type":"number"}]},"data":{"values":[[1],["x"]]}}]}}}`
	if _, err := queryDatasource(context.Background(), c, healthmodels.DatasourceRef{UID: "x"}, nil, time.Now(), time.Now()); err == nil {
		t.Error("want an error")
	}
}
