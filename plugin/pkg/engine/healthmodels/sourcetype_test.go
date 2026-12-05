package healthmodels

import (
	"context"
	"testing"
)

type typedSource struct{ prefixSource }

func (typedSource) SourceType() string { return "Custom" }

func TestModelsCarryTheirSourcesType(t *testing.T) {
	list, err := Sources{prefixSource{prefix: "/"}, typedSource{prefixSource{prefix: "custom/"}}}.Models(context.Background())
	if err != nil || len(list) != 2 || list[0].Type != "" || list[1].Type != "Custom" {
		t.Errorf("Models = %+v, %v; want the type of the source that has one", list, err)
	}
}
