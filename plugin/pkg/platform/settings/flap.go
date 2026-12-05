package settings

import (
	"encoding/json"
	"strconv"
	"strings"
)

// DefaultFlapChanges is how many state changes in the last hour make an entity flapping, unless the
// flappingChanges setting says another number.
const DefaultFlapChanges = 6

// FlapChanges reads jsonData.flappingChanges: a number or text of 2 or more, else the default.
func FlapChanges(jsonData []byte) int {
	var s struct {
		N json.RawMessage `json:"flappingChanges"`
	}
	_ = json.Unmarshal(jsonData, &s)
	// A number, or text (provisioning sends the environment variable's value as text)
	if n, err := strconv.Atoi(strings.Trim(string(s.N), `" `)); err == nil && n >= 2 {
		return n
	}
	return DefaultFlapChanges
}
