package azurehm

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

const APIVersion = "2026-11-01"

// API limits from the getSignalHistory / getHistory request schema.
const (
	maxPageSize = 1000
	// Guards against a server that keeps returning markers.
	maxPagesPerWindow = 50

	// Keeps startAt safely inside the retention despite clock skew and request latency.
	retentionMargin = 5 * time.Minute
	// Retention is how far back Azure keeps health history; older starts are rejected (InvalidStartAt).
	Retention = 30 * 24 * time.Hour
)

var (
	// Resource group names allow letters, digits, '_', '-', '.', '(' and ')'. Nothing here can break
	// out of the quoted Resource Graph strings the ID is placed in.
	modelIDPattern = regexp.MustCompile(`(?i)^/subscriptions/[0-9a-f-]+/resourceGroups/[\w.()-]{1,90}/providers/Microsoft\.CloudHealth/healthmodels/[a-zA-Z][a-zA-Z0-9-]{1,42}[a-zA-Z0-9]$`)
	namePattern    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{1,258}[a-zA-Z0-9]$`)
)

// Owns: the IDs of Azure health models and of their alerts are ARM resource IDs ("/subscriptions/…"). Every ID
// starting with "/" is Azure's, so a malformed one still gets ValidateModelID's error.
func (s *Service) Owns(id string) bool { return strings.HasPrefix(id, "/") }

func (s *Service) SourceName() string { return "Azure Monitor health models" }

// SourceKey is the key the datasource gives the source (healthmodels.Keyer).
func (s *Service) SourceKey() string { return "azure" }

// SourceType is how the UI calls Azure health models.
func (s *Service) SourceType() string { return "Azure Monitor" }

// ValidateModelID accepts only health model resource IDs, so queries can't reach other ARM paths.
func ValidateModelID(id string) error {
	if !modelIDPattern.MatchString(id) {
		return fmt.Errorf("invalid health model resource ID %q", id)
	}
	return nil
}

// Retention is how far back the views have history: Azure's 30 days, or as far as the plugin's own record goes when
// that is further (it keeps what Azure no longer has).
func (s *Service) Retention() time.Duration {
	s.recMu.Lock()
	from := s.recordedFrom
	s.recMu.Unlock()
	if !from.IsZero() {
		if d := s.now().Sub(from); d > Retention {
			return d
		}
	}
	return Retention
}

// ModelName is the health model's resource name, the last segment of its ID (Resource Graph's name for it); "" for
// an ID that isn't a health model's.
func (s *Service) ModelName(modelID string) string {
	if ValidateModelID(modelID) != nil {
		return ""
	}
	return modelID[strings.LastIndex(modelID, "/")+1:]
}

// ValidateName checks entity and signal names against the API's name pattern.
func ValidateName(kind, name string) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("invalid %s name %q", kind, name)
	}
	return nil
}
