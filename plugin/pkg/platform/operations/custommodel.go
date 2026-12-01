package operations

import (
	"encoding/json"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
)

// CustomModel is a custom health model made through the API (docs/reference/custom-models-api.md), by its name: the model as the
// YAML file's structure in JSON, canonical (keys sorted, compact), so the same model again is the same bytes.
type CustomModel struct {
	Definition json.RawMessage   `json:"definition"`
	LastChange *ownership.Change `json:"lastChange,omitempty"`
}
