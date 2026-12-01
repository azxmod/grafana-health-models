package settingsfile

import "github.com/azxmod/grafana-health-models/pkg/platform/seal"

func sealKey() (seal.Key, error) {
	return seal.ParseKey("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
}
