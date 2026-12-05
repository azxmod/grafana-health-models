package core

import (
	"net/url"
	"regexp"
	"strings"
)

// PortalAlertURL opens an Azure Monitor alert's details in the Azure portal, in the alert's tenant.
func PortalAlertURL(id, tenant string) string {
	return Portal(tenant) + "view/Microsoft_Azure_Monitoring_Alerts/AlertDetails.ReactView/alertId/" + url.PathEscape(id)
}

// Portal is the Azure portal's address, with "@<tenant>/" when the tenant is known: someone signed in to several
// directories lands in the right one instead of their default.
func Portal(tenant string) string {
	if tenantPattern.MatchString(tenant) {
		return "https://portal.azure.com/#@" + strings.ToLower(tenant) + "/"
	}
	return "https://portal.azure.com/#"
}

// AlertState is the state change behind a health model alert, from its sourceCreatedId
// ("<model>-<key>_<entity>_<new state>_<epoch ms>"): Degraded or Unhealthy, "" if it can't be read.
func AlertState(sourceCreatedID string) string {
	parts := strings.Split(sourceCreatedID, "_")
	if len(parts) < 3 {
		return ""
	}
	return parts[len(parts)-2]
}

var tenantPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
