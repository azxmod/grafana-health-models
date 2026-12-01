package devseed

import (
	"net/http"
	"regexp"

	"github.com/grafana/grafana-plugin-sdk-go/backend"

	"github.com/azxmod/grafana-health-models/pkg/platform/access"
	"github.com/azxmod/grafana-health-models/pkg/platform/reply"
)

// IniKey is the app's ini key (GF_PLUGIN_<KEY> in the plugin's environment) that turns the seed on: "true". The caller
// registers the resource only then; nothing declares it but the local stack's grafana.ini.
const IniKey = "dev_seed"

// EnvKey is the environment variable Grafana hands the plugin for IniKey.
const EnvKey = "GF_PLUGIN_DEV_SEED"

// API is the seed resource.
type API struct {
	Seeder *Seeder
}

var tagRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// maxPlan is the largest plan the resource reads.
const maxPlan = 32 << 20

// HandleFast is POST seed/fast (a Plan: clears its tag, then writes it) and DELETE seed/fast (?tag=, else every run).
// Org Admins only.
func (a *API) HandleFast(w http.ResponseWriter, r *http.Request) {
	if u := backend.UserFromContext(r.Context()); !access.IsAdmin(u) {
		reply.Fail(w, http.StatusForbidden, "Only org Admins can seed the history.")
		return
	}
	var res Result
	var err error
	switch r.Method {
	case http.MethodPost:
		var plan Plan
		if !reply.Decode(w, r, maxPlan, &plan) {
			return
		}
		if !tagRE.MatchString(plan.Tag) {
			reply.Fail(w, http.StatusBadRequest, "A run's tag is letters, digits, - and _, up to 40.")
			return
		}
		res, err = a.Seeder.Apply(r.Context(), plan)
	case http.MethodDelete:
		tag := r.URL.Query().Get("tag")
		if tag != "" && !tagRE.MatchString(tag) {
			reply.Fail(w, http.StatusBadRequest, "A run's tag is letters, digits, - and _, up to 40.")
			return
		}
		res, err = a.Seeder.Clear(r.Context(), tag)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if err != nil {
		reply.Fail(w, http.StatusInternalServerError, err.Error())
		return
	}
	reply.SendJSON(w, http.StatusOK, res)
}
