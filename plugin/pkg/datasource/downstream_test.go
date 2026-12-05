package datasource

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"

	"github.com/azxmod/grafana-health-models/pkg/datasource/core"
	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
)

// An Azure failure answers as a downstream error, wherever in the engine it was wrapped; the plugin's own errors don't.
func TestAzureFailuresAnswerAsDownstream(t *testing.T) {
	for name, tc := range map[string]struct {
		err        error
		downstream bool
	}{
		"an ARM error answer":           {fmt.Errorf("reading the model: %w", &azure.Error{Status: 403, Code: "AuthorizationFailed", Message: "no"}), true},
		"a timeout or throttle":         {fmt.Errorf("history: %w", &azure.RemoteError{Err: context.DeadlineExceeded}), true},
		"the plugin's own":              {errors.New("the entity has no signal x"), false},
		"wrapped without %w is its own": {fmt.Errorf("history: %v", &azure.Error{Status: 500}), false},
	} {
		d := ds(core.Env{})
		d.handlers["test"] = func(context.Context, core.Query, backend.DataQuery) (data.Frames, error) { return nil, tc.err }
		r := d.query(context.Background(), backend.DataQuery{RefID: "A", JSON: []byte(`{"queryType":"test","modelId":"m","entity":"e","signal":"s"}`)})
		if r.Error == nil {
			t.Fatalf("%s: no error", name)
		}
		if got := r.ErrorSource == backend.ErrorSourceDownstream; got != tc.downstream {
			t.Errorf("%s: source %q, want downstream %v", name, r.ErrorSource, tc.downstream)
		}
	}
}
