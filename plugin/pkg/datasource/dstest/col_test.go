package dstest

import (
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

func TestCol(t *testing.T) {
	f := data.NewFrame("f", data.NewField("a", nil, []string{"x"}), data.NewField("b", nil, []int64{1}))
	if got := Col(f, "b").At(0); got != int64(1) {
		t.Errorf("b = %v", got)
	}
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), `no column "c"`) || !strings.Contains(r.(string), "[a b]") {
			t.Errorf("recovered %v", r)
		}
	}()
	Col(f, "c")
}
