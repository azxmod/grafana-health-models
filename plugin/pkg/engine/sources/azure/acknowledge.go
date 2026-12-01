package azurehm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
	"github.com/azxmod/grafana-health-models/pkg/engine/azure/alerts"
	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// errOldGroup is Azure's 404 for the alert at the path its ID names: an alert of a model that moved names the model's
// old resource group, where there is no model any more. The plugin doesn't read or change such an alert.
var errOldGroup = errors.New("Azure can't find the alert where it names it: the alert names the model's old resource group. Acknowledge it in Azure")

// AlertByID reads one Azure Monitor alert; its ModelID is the listed model it belongs to (alertmodel.go).
func (s *Service) AlertByID(ctx context.Context, id string) (healthmodels.AlertDetails, error) {
	a, err := s.readAlert(ctx, id)
	if err != nil {
		return a, err
	}
	refs, _ := s.refs(ctx)
	if m, ok := refs.resolve(a.ModelID); ok {
		a.ModelID = m
	}
	return a, nil
}

// readAlert is the alert as Azure has it, ModelID the target it names.
func (s *Service) readAlert(ctx context.Context, id string) (healthmodels.AlertDetails, error) {
	d, err := s.alerts.Get(ctx, id)
	var armErr *azure.Error
	if errors.As(err, &armErr) && armErr.Status == http.StatusNotFound {
		return healthmodels.AlertDetails{}, errOldGroup
	}
	if err != nil {
		return healthmodels.AlertDetails{}, err
	}
	return healthmodels.AlertDetails{ID: d.ID, Name: d.Name, ModelID: d.TargetResource, MonitorService: d.MonitorService,
		State: d.State, Condition: d.Condition, Severity: d.Severity, Description: d.Description}, nil
}

// Acknowledge sets a health model alert's state to Acknowledged (Alerts_ChangeState). Only alerts raised by a
// health model the identity can see: the caller passes the visible models.
func (s *Service) Acknowledge(ctx context.Context, id string, visible []healthmodels.Model) (healthmodels.AlertDetails, error) {
	a, err := s.readAlert(ctx, id)
	if err != nil {
		return a, err
	}
	if err := acknowledgeable(a, visible); err != nil {
		return a, err
	}
	if m, ok := newModelRefs(visible).resolve(a.ModelID); ok {
		a.ModelID = m
	}
	if strings.EqualFold(a.State, alerts.StateAcknowledged) {
		return a, nil
	}
	if err := s.alerts.ChangeState(ctx, id, alerts.StateAcknowledged); err != nil {
		return a, err
	}
	s.alertReads.clear()
	s.shared.reset()
	s.alertReads.forgetGood(a.ModelID)
	a.State = alerts.StateAcknowledged
	return a, nil
}

// acknowledgeable reports why an alert may not be acknowledged from Grafana: only health model alerts, of a
// visible model, that aren't closed.
func acknowledgeable(a healthmodels.AlertDetails, visible []healthmodels.Model) error {
	if a.MonitorService != healthModelService {
		return fmt.Errorf("not a health model alert")
	}
	if _, known := newModelRefs(visible).resolve(a.ModelID); !known {
		return fmt.Errorf("the alert's health model isn't visible to this datasource")
	}
	if strings.EqualFold(a.State, alerts.StateClosed) {
		return fmt.Errorf("the alert is closed")
	}
	return nil
}
