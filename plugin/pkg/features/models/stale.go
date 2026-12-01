package models

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// The checks of a model save against the model as it is now (operations.Stale): which parts a save replaces, and whether
// they are still what the page read.

// settingsSame is whether the settings a save changes are not what it replaces from under someone: for each one it
// sets to a new value, the model still has what the page read (or already has the new value).
func (in modelSave) settingsSame(m operations.Model) bool {
	cur := effectiveOf(m)
	ex := in.Expect
	if in.AlertsSource != nil && alertsOf(*in.AlertsSource) != cur.alerts &&
		(ex == nil || ex.AlertsSource == nil || alertsOf(*ex.AlertsSource) != cur.alerts) {
		return false
	}
	if in.Notifications != nil && *in.Notifications != cur.notifications &&
		(ex == nil || ex.Notifications == nil || *ex.Notifications != cur.notifications) {
		return false
	}
	return true
}

// rowSame is whether the subscription row a save replaces is what the page read (or already what it sets).
func (in modelSave) rowSame(m operations.Model) bool {
	e := in.Subscription
	if e == nil {
		return true
	}
	cur := operations.RowOf(m, e.Team)
	return ownership.SameRow(cur, e.Value) || ownership.SameRow(cur, e.Expect)
}

// modelExpect are the settings as the page read them (modelSave.Expect); a missing one wasn't read.
type modelExpect struct {
	AlertsSource  *string `json:"alertsSource"`
	Notifications *bool   `json:"notifications"`
}

type effectiveSettings struct {
	alerts        string
	notifications bool
}

// effectiveOf are the settings as they apply: unset values are the defaults.
func effectiveOf(m operations.Model) effectiveSettings {
	e := effectiveSettings{alerts: alertsOf(m.AlertsSource)}
	e.notifications = m.Notifications == nil || *m.Notifications
	return e
}

func alertsOf(s string) string {
	if strings.EqualFold(strings.TrimSpace(s), "grafana") {
		return "grafana"
	}
	return "azure"
}

// stale answers a save that found its model changed (409 with the model as it is now); false when err isn't
// that.
func (a *API) stale(w http.ResponseWriter, r *http.Request, id string, err error) bool {
	var s operations.StaleError
	if !errors.As(err, &s) {
		return false
	}
	ops := a.Ops.Get()
	rep := a.view(r.Context(), backend.UserFromContext(r.Context()), id)
	last := s.Last
	if last == nil {
		last = ops.ModelOf(id).LastChange
	}
	reply.SendConflict(w, "the model", rep.Rev, last, rep, time.Now())
	return true
}
