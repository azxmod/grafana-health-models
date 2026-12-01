package app

import (
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/frames"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels/maintenance"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/records"
	"github.com/azxmod/grafana-health-models/pkg/engine/ownership"
	"github.com/azxmod/grafana-health-models/pkg/platform/operations"
)

func frame(partial bool, rows ...[2]string) frames.Frame {
	f := frames.Frame{Partial: partial, Cols: map[string][]any{}}
	for _, r := range rows {
		f.Cols["value"] = append(f.Cols["value"], r[0])
	}
	return f
}

func pruneFixture(t *testing.T) modelApi {
	m := newModelApi(t)
	on := true
	if _, err := m.a.ops.Change(func(cur operations.Ops) (operations.Ops, error) {
		cur.Models = map[string]operations.Model{"custom/shop": {}, "custom/gone": {}}
		for k, s := range cur.Models {
			s.Owner, s.Notifications = "1", &on
			s.Subscriptions = ownership.Assigned(map[string][]string{"2": {"web"}})
			cur.Models[k] = s
		}
		return cur, nil
	}); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAModelMissingFor30DaysIsRemovedWithItsMutesAndWindows(t *testing.T) {
	m := pruneFixture(t)
	r := m.a.notifier.Records()
	gone, kept := card.TeamGroup("1", "custom/gone|web"), card.TeamGroup("1", "custom/shop|web")
	for _, g := range []string{gone, kept} {
		if err := r.SetMute(g, records.Mute{Muted: card.Muted{By: "editor"}}); err != nil {
			t.Fatal(err)
		}
	}
	for id, model := range map[string]string{"w1": "custom/gone", "w2": "custom/shop"} {
		w := records.Window{}
		w.ID, w.Targets, w.End = id, []maintenance.Target{{ModelID: model}}, time.Now().Add(24*time.Hour)
		if err := r.PutWindow(w); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	list := []frames.Frame{frame(false, [2]string{"custom/shop", ""})}
	m.a.models.ApplyPruning(list, now)
	m.a.models.ApplyPruning(list, now.Add(29*24*time.Hour))
	if _, ok := m.a.ops.Get().Models["custom/gone"]; !ok {
		t.Fatal("removed before 30 days")
	}
	m.a.models.ApplyPruning(list, now.Add(30*24*time.Hour))
	ops := m.a.ops.Get()
	if _, ok := ops.Models["custom/gone"]; ok || len(ops.Models) != 1 {
		t.Errorf("models = %v, want only shop's", ops.Models)
	}
	if mutes := r.AllMutes(); len(mutes) != 1 || mutes[kept].By != "editor" {
		t.Errorf("mutes = %v, want only the kept model's", mutes)
	}
	if w := r.AllWindows(); len(w) != 1 || w["w2"].Targets[0].ModelID != "custom/shop" {
		t.Errorf("windows = %v, want only the kept model's", w)
	}
	// Back later: no owner and the defaults, as a new model
	if ops.OffModel("custom/gone") || ops.ModelOf("custom/gone").Owner != "" {
		t.Error("a model that came back has the defaults")
	}
}
