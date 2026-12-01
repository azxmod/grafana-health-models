package reply

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/state"
)

// SendJSON answers with the status and v as JSON.
func SendJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// Fail answers a refusal: the status and {"message": msg}, which the pages show as it is.
func Fail(w http.ResponseWriter, status int, msg string) {
	SendJSON(w, status, map[string]string{"message": msg})
}

// Refusal is a request refused: the status and what to tell the page. Body, when set, is the whole answer instead of
// {"message": Msg} (the 409 that carries the document as it is now).
type Refusal struct {
	Status int
	Msg    string
	Body   any
}

// Refuse is a request refused with a message.
func Refuse(status int, msg string) *Refusal { return &Refusal{Status: status, Msg: msg} }

// Send answers the refusal.
func (e *Refusal) Send(w http.ResponseWriter) {
	if e.Body != nil {
		SendJSON(w, e.Status, e.Body)
		return
	}
	Fail(w, e.Status, e.Msg)
}

// Decode reads the request's JSON body (at most limit bytes) into v. A body that isn't valid answers 400 "Invalid
// JSON: ..." and Decode returns false: the handler returns.
func Decode(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, limit)).Decode(v); err != nil {
		Fail(w, http.StatusBadRequest, "Invalid JSON: "+err.Error())
		return false
	}
	return true
}

// OrgHeader is the header Grafana's frontend adds to its requests. A form on another site can post to Grafana with
// the visitor's cookies (and, on an anonymous Grafana, with its role) but cannot set a header, so the resources that
// take a form require it (FromFrontend).
const OrgHeader = "X-Grafana-Org-Id"

// FromFrontend is whether the request carries OrgHeader: it didn't come from a form on another site.
func FromFrontend(h http.Header) bool { return h.Get(OrgHeader) != "" }

// WriteJSON answers 200 with v, or 502 with the error's text: a read of something behind the app failed.
func WriteJSON(w http.ResponseWriter, v any, err error) {
	if err != nil {
		http.Error(w, strings.TrimSpace(err.Error()), http.StatusBadGateway)
		return
	}
	SendJSON(w, http.StatusOK, v)
}

type refused struct {
	status int
	msg    string
}

func (e refused) Error() string { return e.msg }

// Invalid is a save refused for what it asks (400), for SaveFailed.
func Invalid(msg string) error { return refused{http.StatusBadRequest, msg} }

// Forbidden is a change refused for who asks, found under the operations' lock (403), for SaveFailed.
func Forbidden(msg string) error { return refused{http.StatusForbidden, msg} }

// Managed is a change refused because the settings file sets what it changes (423 Locked), for SaveFailed.
func Managed(msg string) error { return refused{http.StatusLocked, msg} }

// SaveFailed answers a save of the operations that failed: refused (Invalid 400, Forbidden 403, Managed 423), a state without a
// usable database (503, problem says why: "No database: <reason>"), another change at the same moment, or a write that failed. problem is asked only for
// a read-only state.
func SaveFailed(w http.ResponseWriter, err error, problem func() string) {
	var r refused
	switch {
	case errors.As(err, &r):
		Fail(w, r.status, r.msg)
	case errors.Is(err, state.ErrReadOnly):
		Fail(w, http.StatusServiceUnavailable, problem())
	case errors.Is(err, state.ErrConflict):
		Fail(w, http.StatusConflict, "Not saved: another change landed at the same moment. Reload the page and try again.")
	case errors.Is(err, state.ErrNotHolder):
		Fail(w, http.StatusServiceUnavailable, "Not saved: another instance of the plugin holds its state. Try again.")
	default:
		Fail(w, http.StatusInternalServerError, "Saving failed: "+err.Error())
	}
}

// OrRead is msg, or the reason Grafana's teams could not be read when err says so.
func OrRead(err error, msg string) string {
	if err != nil {
		return "Can't read the team's admins: " + err.Error()
	}
	return msg
}
