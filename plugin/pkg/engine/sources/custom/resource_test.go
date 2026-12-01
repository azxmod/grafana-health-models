package custom

import (
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

func TestEntityResourceIsTheResourceType(t *testing.T) {
	var e healthmodels.Entity
	e.Properties.ResourceType = "AWS::S3::Bucket"
	id, typ := (&Source{}).EntityResource(e)
	if id != "" || typ != "AWS::S3::Bucket" {
		t.Errorf("EntityResource = %q, %q", id, typ)
	}
}
