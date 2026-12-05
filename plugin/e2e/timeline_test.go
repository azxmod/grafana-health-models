//go:build e2e

package e2e

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/teamsfake"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card/cardtest"
)

// 8. The thread's timeline lives on the card's record: a cause change made while the plugin is stopped is one reply
// after the start, and a flapping window that was open is closed with one merged line. The nested demo's Chat
// (custom/commitments) with real failures: the chat model's AI service unhealthy when the card posts, the lookups
// degraded while Grafana is stopped.
func TestTimelineAcrossARestart(t *testing.T) {
	if testing.Short() {
		t.Skip("takes a few minutes: the plugin waits out a minute before a reply")
	}
	e := newEnv(t)
	const model = "custom/commitments"
	e.ownModel(model, e.teams[0], nil)
	demo := filepath.Join("..", "..", "scripts", "test", "custom-demo.sh")
	set := func(args ...string) {
		if out, err := exec.Command(demo, args...).CombinedOutput(); err != nil {
			t.Fatalf("custom-demo.sh %v: %v\n%s", args, err, out)
		}
	}
	chat := func(status, state string) card.Payload {
		return cardtest.Build(cardtest.Spec{
			Kind: status, Entity: "chat", State: state, GrafanaAlert: true, NoAzureLinks: true, GrafanaURL: e.base,
			ModelID: model, Model: "commitments", Commitment: "TEST · chat", Severity: "Sev2", Description: "End-to-end test",
		})
	}
	set("reset")
	t.Cleanup(func() {
		set("reset")
		e.notify(chat("resolved", "Unhealthy"))
	})
	set("set", "chat-model", "unhealthy")

	// The card posts once the graph shows the AI service failing and nothing else (a state left over from an earlier
	// run takes a minute or two to go): its record has that one end
	e.must(retry(5*time.Minute, func() bool {
		states := e.graphStates(model, "chat")
		return states["AI service"] == "Unhealthy" && states["Lookups"] != "Degraded" && states["Lookups"] != "Unhealthy"
	}), "the graph shows the AI service failing and the lookups healthy")
	e.must(retry(4*time.Minute, func() bool {
		e.notify(chat("firing", "Unhealthy"))
		return strings.Contains(string(joinActs(e.activities("chat"))), "Cause: AI service")
	}), "the card names the AI service as its cause")
	var conv string
	for _, r := range e.activities("chat") {
		conv = r.Conversation
	}
	replies := func() []string {
		var out []string
		for _, r := range e.allActivities() {
			if r.Kind == teamsfake.KindReply && r.Conversation == conv {
				out = append(out, string(r.Activity))
			}
		}
		return out
	}
	count := func(text string) int {
		n := 0
		for _, r := range replies() {
			if strings.Contains(r, text) {
				n++
			}
		}
		return n
	}
	cardKey := func() string {
		for key := range e.section("cards") {
			if strings.Contains(key, model+"|chat") && strings.Contains(key, e.teams[0].id) {
				return key
			}
		}
		return ""
	}
	e.must(cardKey() != "", "the card's record")

	// A cause change while the plugin is stopped: one reply after the start
	e.stop()
	set("set", "lookup-queries", "degraded")
	time.Sleep(50 * time.Second) // Prometheus scrapes every 15 s
	e.start()
	e.must(retry(4*time.Minute, func() bool { return count("Lookups  Degraded") >= 1 }), "the cause change made while stopped is told", replies())
	time.Sleep(90 * time.Second)
	e.ok(count("Lookups  Degraded") == 1, "it is told once", count("Lookups  Degraded"))
	e.ok(count("AI service") == 0, "the end that didn't change says nothing", replies())

	// An open flapping window: closed with one merged line after the start
	e.stop()
	key := cardKey()
	e.editStateDoc("card", key, func(doc map[string]any) {
		tl, _ := doc["timeline"].(map[string]any)
		ends, _ := tl["ends"].(map[string]any)
		for id, v := range ends {
			if end, _ := v.(map[string]any); end["title"] == "Lookups" {
				now := time.Now().UTC()
				tl["flaps"] = map[string]any{id: map[string]any{"title": "Lookups", "first": now.Add(-11 * time.Minute).Format(time.RFC3339),
					"last": now.Add(-8 * time.Minute).Format(time.RFC3339), "count": 4, "states": []string{"Degraded", "Healthy"}}}
			}
		}
		e.must(tl["flaps"] != nil, "the Lookups end is on the record", string(mustJSON(tl)))
	})
	e.start()
	e.must(retry(4*time.Minute, func() bool { return count("Lookups  Degraded ⇄ Healthy · 4× in 3 min") >= 1 }), "the open window closes with its one line", replies())
	time.Sleep(90 * time.Second)
	e.ok(count("Lookups  Degraded ⇄ Healthy") == 1, "once", count("Lookups  Degraded ⇄ Healthy"))
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func joinActs(recs []teamsfake.Record) []byte {
	var b []byte
	for _, r := range recs {
		b = append(b, r.Activity...)
	}
	return b
}

// stop and start Grafana's container, the app holding the state again after start.
func (e *env) stop() {
	e.t.Helper()
	if out, err := exec.Command("docker", "stop", e.container).CombinedOutput(); err != nil {
		e.t.Fatalf("docker stop: %v\n%s", err, out)
	}
}

func (e *env) start() {
	e.t.Helper()
	if out, err := exec.Command("docker", "start", e.container).CombinedOutput(); err != nil {
		e.t.Fatalf("docker start: %v\n%s", err, out)
	}
	e.waitHolding("Grafana started, the app holds the state")
}

// graphStates are the states by entity title of the graph below entity, nested models opened along the failing path.
func (e *env) graphStates(model, entity string) map[string]string {
	e.t.Helper()
	body := map[string]any{"queries": []any{map[string]any{"refId": "A", "datasource": map[string]string{"uid": "azxmod-healthmodels-datasource"},
		"queryType": "graph", "modelId": model, "entity": entity, "expandNested": true}}, "from": "now-1h", "to": "now"}
	code, out, err := e.do("POST", "/api/ds/query", body, nil)
	if err != nil || code != 200 {
		return nil
	}
	var r struct {
		Results map[string]struct {
			Frames []struct {
				Schema struct {
					Name   string `json:"name"`
					Fields []struct {
						Name string `json:"name"`
					} `json:"fields"`
				} `json:"schema"`
				Data struct {
					Values [][]any `json:"values"`
				} `json:"data"`
			} `json:"frames"`
		} `json:"results"`
	}
	if json.Unmarshal(out, &r) != nil {
		return nil
	}
	states := map[string]string{}
	for _, f := range r.Results["A"].Frames {
		if f.Schema.Name != "nodes" {
			continue
		}
		col := map[string]int{}
		for i, fl := range f.Schema.Fields {
			col[fl.Name] = i
		}
		for i := range f.Data.Values[col["id"]] {
			title, _ := f.Data.Values[col["title"]][i].(string)
			state, _ := f.Data.Values[col["state"]][i].(string)
			states[title] = state
		}
	}
	return states
}
