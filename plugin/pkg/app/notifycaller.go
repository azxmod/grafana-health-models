package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

// notifyCaller lets only the contact point's identity through (notify.NotifyAccount): the webhook posts cards, so a
// signed-in Viewer or an anonymous caller must not reach it. The identity is the app's own service account. Its login
// is asked of Grafana when first needed (appLogin), not learned by the sync loop, so the webhook works as soon as the
// app runs. An org Admin passes without it. While the login can't be had, a caller that isn't an Admin gets 503, and
// Grafana sends the notification again; a caller that is refused gets 403.
func (a *App) notifyCaller(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := backend.UserFromContext(r.Context())
		if !access.NotifyAccount(u, "") {
			login, err := a.appLogin(r.Context())
			if err != nil {
				http.Error(w, "the plugin can't tell yet who it is in Grafana; try again", http.StatusServiceUnavailable)
				return
			}
			if !access.NotifyAccount(u, login) {
				http.Error(w, "only Grafana's alerting (an org Admin or the app's own service account) may post notifications", http.StatusForbidden)
				return
			}
		}
		h(w, r)
	}
}

// appLogin is the login of the service account the app's token is, asked of Grafana (GET /api/user) and kept once
// answered; every call tries again until it has. The SDK's user has no identity type, so Grafana is asked that it is a
// service account, not a person.
func (a *App) appLogin(ctx context.Context) (string, error) {
	if login, _ := a.notifyLogin.Load().(string); login != "" {
		return login, nil
	}
	who := a.whoami
	if who == nil {
		if a.grafana == nil {
			return "", errors.New("the plugin has no Grafana access (service account)")
		}
		who = a.grafana.Whoami
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	me, err := who(ctx)
	if err != nil {
		return "", err
	}
	if !me.IsServiceAccount() || me.Login == "" {
		return "", errors.New("the app isn't signed in to Grafana as a service account")
	}
	a.notifyLogin.Store(me.Login)
	return me.Login, nil
}

// externalURL gives every resource request Grafana's own address (its root_url, from the request's Grafana
// configuration) as the notifier's external URL (notify.WithExternalURL), which the cards link to.
func externalURL(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, err := backend.GrafanaConfigFromContext(r.Context()).AppURL(); err == nil && u != "" {
			r = r.WithContext(notify.WithExternalURL(r.Context(), u))
		}
		h.ServeHTTP(w, r)
	})
}

// editors lets Grafana Editors and Admins through (access.CanChange), and the datasource's service account when
// datasource is set.
func editors(h http.HandlerFunc, datasource bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := backend.UserFromContext(r.Context())
		if !access.CanChange(u) && !(datasource && access.DatasourceAccount(u, backend.PluginConfigFromContext(r.Context()).OrgID)) {
			http.Error(w, "needs the Editor or Admin role", http.StatusForbidden)
			return
		}
		h(w, r)
	}
}
