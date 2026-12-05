package settings

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

// DefaultReopenWithin is how long after its card recovered an alert that fires again is the same incident and card
// (marked flapping), unless the reopenWithin setting says another time.
const DefaultReopenWithin = 10 * time.Minute

// ReopenWithin reads jsonData.reopenWithin, in minutes (a number or text; provisioning sends the environment variable's
// value as text): 0 turns the flap rule off (every alert after a recovery is a new incident), empty or invalid is
// the default. The notifier takes a negative duration as off.
func ReopenWithin(jsonData []byte) time.Duration {
	var s struct {
		N json.RawMessage `json:"reopenWithin"`
	}
	_ = json.Unmarshal(jsonData, &s)
	n, err := strconv.Atoi(strings.Trim(string(s.N), `" `))
	switch {
	case err != nil || n < 0 || n > 24*60:
		return DefaultReopenWithin
	case n == 0:
		return -1
	}
	return time.Duration(n) * time.Minute
}
