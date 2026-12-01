package azurehm

import (
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/cloudhealth/armcloudhealth"
)

// A signal's and Resource Health's error text and reportedAt reach the entity as the API gave them.
func TestEntityKeepsSignalAndResourceHealthErrors(t *testing.T) {
	at := time.Date(2026, 5, 4, 9, 30, 0, 0, time.UTC)
	msg, rhMsg, name := "Metrics query failed: no access", "Insufficient permissions (HTTP 403)", "cpu"
	state := armcloudhealth.HealthStateUnknown
	e := entityFrom(&armcloudhealth.Entity{Name: &name, Properties: &armcloudhealth.EntityProperties{
		SignalGroups: &armcloudhealth.SignalGroups{AzureResource: &armcloudhealth.AzureResourceSignals{
			Signals:        []*armcloudhealth.AzureResourceSignal{{Name: &name, Status: &armcloudhealth.SignalStatus{HealthState: &state, Error: &msg, ReportedAt: &at}}},
			ResourceHealth: &armcloudhealth.AzureResourceHealthSignal{Status: &armcloudhealth.AzureResourceHealthSignalStatus{HealthState: &state, Error: &rhMsg, ReportedAt: &at}},
		}},
	}})
	s := e.Properties.SignalGroups.AllSignals()[0].Status
	if s.Error != msg || !s.ReportedAt.Equal(at) {
		t.Errorf("signal status = %q at %v", s.Error, s.ReportedAt)
	}
	rh := e.Properties.SignalGroups.ResourceHealthSignal()
	if rh == nil || rh.Status.Error != rhMsg || !rh.Status.ReportedAt.Equal(at) {
		t.Errorf("resource health = %+v", rh)
	}
}
