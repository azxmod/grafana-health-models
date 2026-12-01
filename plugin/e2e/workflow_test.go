//go:build e2e

package e2e

import (
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/teamsfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/state"
	"github.com/azxmod/grafana-health-models/pkg/platform/seal"
)

// workflowRecords are the calls the fake channel got through a team's Workflow link for the entity's card.
func (e *env) workflowRecords(entity string) []teamsfake.Record {
	var out []teamsfake.Record
	for _, r := range e.activities(entity) {
		if r.Kind == teamsfake.KindWorkflow {
			out = append(out, r)
		}
	}
	return out
}

// workflowOf is the team's Workflow link as the state keeps it.
func (e *env) workflowOf(t e2eTeam) string {
	e.t.Helper()
	var doc struct {
		Workflow string `json:"workflow"`
	}
	_, ok, err := e.stateStore().Get(state.KindTeam, t.id, &doc)
	e.must(err == nil && ok, "the team's document read", t.id, err)
	return doc.Workflow
}

// withWorkflow gives the team a Workflow link in place of its channel (cleanup puts the channel back); false: the
// plugin has no state encryption key, so the scenario can't run.
func (e *env) withWorkflow(t e2eTeam, link string) bool {
	e.t.Helper()
	var code int
	var body []byte
	ok := retry(time.Minute, func() bool {
		var err error
		code, body, err = e.do(http.MethodPut, appResources+"teams/"+t.id, map[string]any{"channel": "", "workflowUrl": link}, nil)
		return err == nil && code != http.StatusServiceUnavailable
	})
	e.must(ok, "the Workflow link saved", code, string(body))
	if code == http.StatusBadRequest && strings.Contains(string(body), "state encryption key") {
		return false
	}
	e.must(code == http.StatusOK, "the Workflow link saved", code, string(body))
	e.t.Cleanup(func() {
		e.do(http.MethodPut, appResources+"teams/"+t.id, map[string]any{"channel": t.channel, "removeWorkflow": true}, nil)
	})
	return true
}

// 17. A team's Workflow link is stored sealed (no URL in the state file), posts through its URL, and is read again
// across a restart.
func TestAWorkflowLinkIsStoredSealedAndPosts(t *testing.T) {
	e := newEnv(t)
	b := e.teams[1]
	link := "https://e2e.example.invalid/workflows/" + e.run + "?sig=s3cret"
	if !e.withWorkflow(b, link) {
		t.Skip("the Grafana has no state encryption key (GRAFANA_STATE_ENCRYPTION_KEY in .env, ./scripts/dev/start.sh makes one)")
	}
	stored := e.workflowOf(b)
	e.ok(strings.HasPrefix(stored, seal.Prefix) && !strings.Contains(stored, "s3cret"), "the link is sealed in the state file", stored[:min(len(stored), 12)])
	code, body, err := e.do(http.MethodGet, appResources+"teams/"+b.id, nil, nil)
	e.ok(err == nil && code == http.StatusOK && !strings.Contains(string(body), "s3cret") && strings.Contains(string(body), `"workflowSet":true`), "the API says it is set and never returns it")

	entity := "e2e-" + e.run + "-owners"
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	e.ok(len(e.workflowRecords(entity)) == 1, "the card is posted through the Workflow link", kinds(e.activities(entity)))

	e.restart()
	e.ok(strings.HasPrefix(e.workflowOf(b), seal.Prefix), "the link is still sealed after a restart")
	e.notify(e.alert(entity, "resolved", "Unhealthy"))
	e.ok(len(e.workflowRecords(entity)) >= 1, "the team still posts through it")
}

// 18. A plain link written into the state while Grafana is stopped is sealed when it starts, and still posts.
func TestAPlainWorkflowLinkIsSealedAtStart(t *testing.T) {
	e := newEnv(t)
	b := e.teams[1]
	if !e.withWorkflow(b, "https://e2e.example.invalid/workflows/first") {
		t.Skip("the Grafana has no state encryption key")
	}
	plain := "https://e2e.example.invalid/workflows/" + e.run + "?sig=plainsig"

	if out, err := exec.Command("docker", "stop", e.container).CombinedOutput(); err != nil {
		t.Fatalf("docker stop: %v\n%s", err, out)
	}
	e.editStateDoc(state.KindTeam, b.id, func(doc map[string]any) {
		doc["workflow"] = plain
	})
	if out, err := exec.Command("docker", "start", e.container).CombinedOutput(); err != nil {
		t.Fatalf("docker start: %v\n%s", err, out)
	}
	e.waitHolding("Grafana started, the app holds the state")

	var sealed string
	e.ok(retry(30*time.Second, func() bool { sealed = e.workflowOf(b); return strings.HasPrefix(sealed, seal.Prefix) }), "the plain link is sealed at start")
	e.ok(!strings.Contains(e.stateText(state.KindTeam), "plainsig"), "no plain link is left in the state")

	entity := "e2e-" + e.run + "-owners"
	e.notify(e.alert(entity, "firing", "Unhealthy"))
	e.ok(len(e.workflowRecords(entity)) == 1, "the sealed link posts", kinds(e.activities(entity)))
}
