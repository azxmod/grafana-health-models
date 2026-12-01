package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/platform/access/accesstest"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
	"github.com/azxmod/grafana-health-models/pkg/platform/seal"
)

// testKey and otherKey are 32 bytes in base64.
const (
	testKey  = "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
	otherKey = "Hx4dHBsaGRgXFhUUExIREA8ODQwLCgkIBwYFBAMCAQA="
)

const planLink = "https://prod-1.uksouth.logic.azure.com/workflows/secret-signature"

func putTeam(a *App, id, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPut, "/teams/"+id, strings.NewReader(body))
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	a.teams.HandlePut(w, as(r, "root", "Admin"))
	return w
}

// Without a key a new Workflow link is refused; with one it is stored sealed and posts through its URL.
func TestWorkflowLinkNeedsTheKeyAndIsStoredSealed(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	t.Setenv(testStateEnv, file)
	a := newInstance(t)
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	w := putTeam(a, "1", `{"workflowUrl":"`+planLink+`"}`)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "Set the state encryption key on the plugin page first") {
		t.Errorf("without a key: %d %s", w.Code, w.Body)
	}
	a.Dispose()

	a = newInstanceWith(t, map[string]string{"stateEncryptionKey": testKey})
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	if w := putTeam(a, "1", `{"workflowUrl":"`+planLink+`"}`); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "secret-signature") {
		t.Fatalf("with a key: %d %s", w.Code, w.Body)
	}
	b := stateText(t, file)
	if bytes.Contains(b, []byte("secret-signature")) || !bytes.Contains(b, []byte(seal.Prefix)) {
		t.Errorf("state: %s", b)
	}
	n := a.ops.Get().ForNotifier()
	if len(n.Teams) != 1 || n.Teams[0].Targets[card.KindWorkflow] != planLink {
		t.Errorf("the team posts through the opened link: %+v", n.Teams)
	}
}

// A plain link in the state is sealed when the instance with a key takes the file; without a key it keeps
// working and is flagged.
func TestPlainWorkflowLinksAreSealedAtStart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "state")
	t.Setenv(testStateEnv, file)
	a := newInstance(t)
	waitHolding(t, a)
	if _, err := a.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Teams = map[string]operations.Team{"1": {Workflow: planLink}}
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	if got := a.ops.Get().Shown().Teams["1"]; got.WorkflowState != operations.LinkPlain || !got.WorkflowSet {
		t.Errorf("without a key: %+v", got)
	}
	if n := a.ops.Get().ForNotifier(); len(n.Teams) != 1 || n.Teams[0].Targets[card.KindWorkflow] != planLink {
		t.Errorf("a plain link works: %+v", n.Teams)
	}
	a.Dispose()
	time.Sleep(100 * time.Millisecond)

	a = newInstanceWith(t, map[string]string{"stateEncryptionKey": testKey})
	defer a.Dispose()
	waitHolding(t, a)
	b := stateText(t, file)
	if bytes.Contains(b, []byte("secret-signature")) || !bytes.Contains(b, []byte(seal.Prefix)) {
		t.Errorf("not sealed at start: %s", b)
	}
	if n := a.ops.Get().ForNotifier(); len(n.Teams) != 1 || n.Teams[0].Targets[card.KindWorkflow] != planLink {
		t.Errorf("after sealing: %+v", n.Teams)
	}
}

// The PUT checks the typed link before sealing it, says why an invalid key is refused, and a save of the link the team
// already has records no change.
func TestPutWorkflowLinkChecksAndKeepsLastChange(t *testing.T) {
	t.Setenv(testStateEnv, filepath.Join(t.TempDir(), "state"))
	a := newInstanceWith(t, map[string]string{"stateEncryptionKey": "not a key"})
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	if w := putTeam(a, "1", `{"workflowUrl":"`+planLink+`"}`); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "The state encryption key is invalid") {
		t.Errorf("invalid key: %d %s", w.Code, w.Body)
	}
	a.Dispose()

	a = newInstanceWith(t, map[string]string{"stateEncryptionKey": testKey})
	defer a.Dispose()
	waitHolding(t, a)
	a.access = accesstest.Access()
	a.models.Access = a.access
	a.teams.Access = a.access
	if w := putTeam(a, "1", `{"workflowUrl":"enc:v1:AAAA"}`); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "https://") {
		t.Errorf("a typed sealed value: %d %s", w.Code, w.Body)
	}
	if w := putTeam(a, "1", `{"workflowUrl":"`+planLink+`"}`); w.Code != http.StatusOK {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	before := a.ops.Get().Teams["1"]
	if w := putTeam(a, "1", `{"workflowUrl":"`+planLink+`"}`); w.Code != http.StatusOK {
		t.Fatalf("same link: %d %s", w.Code, w.Body)
	}
	after := a.ops.Get().Teams["1"]
	if after.Workflow != before.Workflow || !after.LastChange.At.Equal(before.LastChange.At) {
		t.Errorf("a save of the same link changed the team: %+v -> %+v", before, after)
	}
}
