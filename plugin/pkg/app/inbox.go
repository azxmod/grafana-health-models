package app

import (
	"net/http"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/features/notifyinbox"
)

// notifyInbox is the stored notifications of the instances that don't hold the state (pkg/features/notifyinbox).
func (a *App) notifyInbox(n *notify.Notifier) *notifyinbox.Inbox {
	return &notifyinbox.Inbox{
		H:           a.database.Handle,
		Handle:      n.HandleNotify,
		ExternalURL: notify.ExternalURL,
		WithURL:     notify.WithExternalURL,
		Begin:       a.state.Begin,
	}
}

// notifyOrStore serves POST /notify: on the instance that holds the state the notifier handles it (writes); on a
// replica that sees another one holding it, the notification is stored in the database and answered 204 for the
// holder to handle (the inbox), so the card is posted by the next round of the holder, not by a later flush.
func (a *App) notifyOrStore(inbox *notifyinbox.Inbox, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.state.Holding() && a.state.OtherHolds() {
			inbox.Add(w, r)
			return
		}
		h(w, r)
	}
}
