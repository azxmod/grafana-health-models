package rendering

import (
	"encoding/json"
	"strconv"
	"strings"
)

// Bool is a boolean setting as provisioning may write it: true or false, or the text of an environment variable
// ("true", "false", or "" when it isn't set, which is no value).
type Bool struct{ Value, Set bool }

func (b *Bool) UnmarshalJSON(data []byte) error {
	*b = Bool{}
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		return nil
	}
	switch v := v.(type) {
	case bool:
		*b = Bool{Value: v, Set: true}
	case string:
		if p, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			*b = Bool{Value: p, Set: true}
		}
	}
	return nil
}
