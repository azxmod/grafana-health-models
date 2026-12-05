//go:build e2e

package e2e

import (
	"os/exec"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/db"
)

// 19. The state's lease belongs to another instance that stopped renewing it (a second Grafana on the database that
// crashed): the app starts, waits for it, refuses to post meanwhile, and takes the state once the lease has expired and
// stood still for a whole lease time, then posts again and updates the card it posted before.
func TestStateTakenOverAfterAnotherInstanceCrashed(t *testing.T) {
	e := newEnv(t)
	entity := "e2e-" + e.run + "-lease"
	e.notify(e.alert(entity, "firing", "Degraded"))
	e.must(kinds(e.activities(entity)) == "post update", "the first card posts", kinds(e.activities(entity)))

	if out, err := exec.Command("docker", "stop", e.container).CombinedOutput(); err != nil {
		t.Fatalf("docker stop: %v\n%s", err, out)
	}
	// The database is edited while Grafana is stopped (the file is replaced, which a running app would not see)
	e.withDB(true, func(d *db.DB) {
		exp := time.Now().Add(45 * time.Second).UnixMicro()
		res, err := d.SQL().Exec("UPDATE hm_lease SET holder = 'e2e-other', expires_at = ? WHERE name = 'state'", exp)
		n, _ := res.RowsAffected()
		if err == nil && n == 0 {
			_, err = d.SQL().Exec("INSERT INTO hm_lease (name, holder, expires_at) VALUES ('state', 'e2e-other', ?)", exp)
		}
		e.must(err == nil, "the other holder's lease written", err)
	})
	if out, err := exec.Command("docker", "start", e.container).CombinedOutput(); err != nil {
		t.Fatalf("docker start: %v\n%s", err, out)
	}

	e.must(retry(90*time.Second, func() bool {
		code, _, _ := e.do("GET", appResources+"operations", nil, nil)
		return code == 200
	}), "Grafana answers")
	e.ok(!e.holding(), "the app waits while the other instance's lease stands")
	code, _, _ := e.do("POST", appResources+"notify", e.alert(entity, "firing", "Unhealthy"), nil)
	e.ok(code == 503, "a card is refused while the state is waiting", code)

	e.waitHolding("the lease expired and the app took the state")
	e.notify(e.alert(entity, "resolved", "Degraded"))
	recs := e.activities(entity)
	e.ok(kinds(recs) == "post update update reply", "resolved updates the same card after the takeover", kinds(recs))
}
