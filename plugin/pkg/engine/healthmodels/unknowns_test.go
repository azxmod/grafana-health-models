package healthmodels

import "testing"

func sigs(state string) []Signal {
	var s Signal
	s.Name = "s"
	s.Status.HealthState = state
	return []Signal{s}
}

// Unknowns turns every state of an entity Unknown, whatever kind of signal group it has.
func TestUnknownsCoversEveryKindOfSignalGroup(t *testing.T) {
	var e Entity
	e.Name = "web"
	e.Properties.HealthState = "Unhealthy"
	g := &e.Properties.SignalGroups
	g.AzureResource = &struct {
		AzureResourceID string          `json:"azureResourceId"`
		Signals         []Signal        `json:"signals"`
		ResourceHealth  *ResourceHealth `json:"resourceHealth"`
	}{Signals: sigs("Degraded"), ResourceHealth: &ResourceHealth{}}
	g.AzureResource.ResourceHealth.Status.HealthState = "Unhealthy"
	g.AzureLogAnalytics = &struct {
		LogAnalyticsWorkspaceResourceID string   `json:"logAnalyticsWorkspaceResourceId"`
		Signals                         []Signal `json:"signals"`
	}{Signals: sigs("Healthy")}
	g.AzureMonitorWorkspace = &struct {
		AzureMonitorWorkspaceResourceID string   `json:"azureMonitorWorkspaceResourceId"`
		Signals                         []Signal `json:"signals"`
	}{Signals: sigs("Unhealthy")}
	g.External = &struct {
		Signals []Signal `json:"signals"`
	}{Signals: sigs("Healthy")}
	g.Datasources = &struct {
		Signals []Signal `json:"signals"`
	}{Signals: sigs("Degraded")}

	got := ModelSnapshot{Entities: []Entity{e}, Relationships: []Relationship{{Name: "r"}}}.Unknowns()
	if len(got.Relationships) != 1 || len(got.Entities) != 1 || got.Entities[0].Properties.HealthState != "Unknown" {
		t.Fatalf("snapshot = %+v", got)
	}
	for _, s := range got.Entities[0].Properties.SignalGroups.AllSignals() {
		if s.Status.HealthState != "Unknown" {
			t.Errorf("signal %s is %s", s.Name, s.Status.HealthState)
		}
	}
	if n := len(got.Entities[0].Properties.SignalGroups.AllSignals()); n != 5 {
		t.Errorf("%d signals checked; want one from each of the 5 groups", n)
	}
	if rh := got.Entities[0].Properties.SignalGroups.AzureResource.ResourceHealth.Status.HealthState; rh != "Unknown" {
		t.Errorf("Resource Health is %s", rh)
	}
	// an entity without signal groups is just Unknown
	var bare Entity
	bare.Properties.HealthState = "Healthy"
	if u := (ModelSnapshot{Entities: []Entity{bare}}).Unknowns(); u.Entities[0].Properties.HealthState != "Unknown" {
		t.Error("an entity without signals stays as it was")
	}
}
