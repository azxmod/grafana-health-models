package ids

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

const (
	// AppID is this app (its pages, such as Mute and Acknowledge)
	AppID = "azxmod-healthmodels-app"
	// DatasourceUID is the provisioned AzX Health Models datasource (the alert rules' query, pkg/features/install)
	DatasourceUID = "azxmod-healthmodels-datasource"
	// DatasourceType is the datasource plugin's ID: every datasource of this type is one connection the app reads models through
	DatasourceType = "azxmod-healthmodels-datasource"
	// FolderUID and FolderTitle are the folder the app's dashboards, library panels and alert rules go in
	FolderUID   = "azxmod-healthmodels-folder"
	FolderTitle = "AzX Health Models"
	// AlertsRuleUID is the alert rule that posts the cards (pkg/features/install) of the provisioned datasource (the
	// other datasources' are AlertsRuleUIDOf); the card of an alert Grafana raised from health states links it
	AlertsRuleUID = "azxmod-healthmodels-alerts"
	// ErrorsRuleUID is the alert rule on the provisioned datasource's read errors (pkg/features/install), which the
	// "can't read" card links (the other datasources' are ErrorsRuleUIDOf)
	ErrorsRuleUID = "azxmod-healthmodels-errors"
	// EnrichedRuleUID is the prefix of the alert rules that hand a team's open cards to its contact point
	// (pkg/features/install, EnrichedRuleUIDOf)
	EnrichedRuleUID = "azxmod-healthmodels-enriched"
	// EnrichedLabel marks the enriched alerts (the rule's label); the notifier ignores alerts that have it
	EnrichedLabel = "azxmod_enriched"
	// CardContactPoint is the webhook to the app's notify resource (pkg/features/install makes it);
	// a team's contact point can't be it (its alerts would become cards again)
	CardContactPoint = "AzX Health Models cards"
	// legacyCardContactPoint is the name the card webhook had when a provisioning file made it
	legacyCardContactPoint = "Microsoft Teams (card)"
)

// ModelKey is the key a model is compared by wherever models are kept (the operations, the timeline's tables): its ID
// in its current form, lower-cased and trimmed.
func ModelKey(id string) string { return strings.ToLower(strings.TrimSpace(id)) }

// IsCardContactPoint is whether the contact point (by name) turns alerts into cards, as the webhook does now or did
// before: a team can't have it as its own.
func IsCardContactPoint(name string) bool {
	return name == CardContactPoint || name == legacyCardContactPoint
}

// MaxRuleUIDLength is the longest UID Grafana takes for an alert rule.
const MaxRuleUIDLength = 40

// EnrichedRuleUIDOf is the UID of the enriched alert rule of the Grafana team (its ID); "" when it would be longer
// than Grafana takes.
func EnrichedRuleUIDOf(team string) string {
	uid := EnrichedRuleUID + "-" + team
	if len(uid) > MaxRuleUIDLength {
		return ""
	}
	return uid
}

// AlertsRuleUIDOf is the UID of a datasource's alerts rule: AlertsRuleUID for the provisioned datasource, else that with
// a short hash of the datasource's UID (a datasource UID can be as long as Grafana's rule UID limit).
func AlertsRuleUIDOf(datasource string) string { return datasourceRuleUID(AlertsRuleUID, datasource) }

// ErrorsRuleUIDOf is the UID of a datasource's errors rule (see AlertsRuleUIDOf).
func ErrorsRuleUIDOf(datasource string) string { return datasourceRuleUID(ErrorsRuleUID, datasource) }

func datasourceRuleUID(base, datasource string) string {
	if datasource == "" || datasource == DatasourceUID {
		return base
	}
	sum := sha256.Sum256([]byte(datasource))
	return base + "-" + hex.EncodeToString(sum[:4])
}

// IsDatasourceRuleUID is whether the rule UID is the alerts or errors rule of some datasource (the provisioned one's
// included).
func IsDatasourceRuleUID(uid string) bool {
	for _, base := range []string{AlertsRuleUID, ErrorsRuleUID} {
		if uid == base {
			return true
		}
		if rest, ok := strings.CutPrefix(uid, base+"-"); ok && len(rest) == 8 {
			if _, err := hex.DecodeString(rest); err == nil {
				return true
			}
		}
	}
	return false
}
