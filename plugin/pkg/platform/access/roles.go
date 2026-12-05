package access

import (
	"fmt"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// CanChange is whether u may mute and schedule maintenance: Grafana Editors and Admins (the organization role), not
// Viewers.
func CanChange(u *backend.User) bool {
	return u != nil && (u.Role == "Editor" || u.Role == "Admin")
}

// NotifyAccount is whether u may post notifications (POST notify): Grafana Admins (the test tools), and the service
// account the app made for the alert webhook (install.Webhook), whose login serviceAccount is. Grafana keeps logins
// unique across users and service accounts, so while that account exists no person has its login; the email check
// is the same guard DatasourceAccount has. Everyone else, anonymous and Viewers included, is refused: the endpoint
// posts cards to the teams' channels. serviceAccount "" (not made yet): Admins only.
func NotifyAccount(u *backend.User, serviceAccount string) bool {
	if u == nil {
		return false
	}
	return u.Role == "Admin" || (serviceAccount != "" && u.Login == serviceAccount && !strings.Contains(u.Email, "@"))
}

// DatasourceAccount is whether u is the datasource's managed service account in the request's organization
// (sa-<org>-extsvc-<plugin ID>), which the openCards query reads the resource as: the whole login, and no email
// address (Grafana gives a service account its login as its email; a person signing up has a real address).
func DatasourceAccount(u *backend.User, orgID int64) bool {
	if orgID == 0 {
		orgID = 1 // Grafana's first organization; the app supports one
	}
	return u != nil && !strings.Contains(u.Email, "@") && u.Login == fmt.Sprintf("sa-%d-extsvc-azxmod-healthmodels-datasource", orgID)
}
