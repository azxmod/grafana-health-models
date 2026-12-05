package alerts

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/azure"
)

// APIVersion is the Alerts Management API (Microsoft.AlertsManagement) this package calls: the newest GA version
// that has Alerts_GetById and Alerts_ChangeState.
const APIVersion = "2019-03-01"

// Alert states (Alerts_ChangeState's newState).
const (
	StateNew          = "New"
	StateAcknowledged = "Acknowledged"
	StateClosed       = "Closed"
)

// Client reads and changes Azure Monitor alerts as the datasource's Azure identity.
type Client struct{ c *azure.Client }

func New(c *azure.Client) *Client { return &Client{c: c} }

// Alert is a row of the alerts table (Resource Graph's alertsmanagementresources). Entity and EntityName come from
// a health model alert's context, and are empty for other alerts.
type Alert struct {
	// ID is the alert's ARM ID, under its target resource.
	ID string `json:"id"`
	// SourceCreatedID is the alert source's key for what raised the alert.
	SourceCreatedID string     `json:"sourceCreatedId"`
	Fired           time.Time  `json:"fired"`
	Resolved        *time.Time `json:"resolved"`
	EntityName      string     `json:"entityName"`
	Entity          string     `json:"entity"`
	Severity        string     `json:"severity"`
	Condition       string     `json:"condition"`
	State           string     `json:"state"`
	Name            string     `json:"name"`
	Description     string     `json:"description"`
	// TargetResource is the resource the alert was raised on (a health model's ID); set by Fired only.
	TargetResource string `json:"modelId"`
	// TenantID is the alert's Microsoft Entra tenant.
	TenantID string `json:"tenantId"`
}

// Details is one alert, read by its ID (Alerts_GetById).
type Details struct {
	ID             string
	Name           string
	TargetResource string
	MonitorService string
	State          string // New, Acknowledged, Closed
	Condition      string // Fired, Resolved
	Severity       string
	Description    string
}

// literal says whether s can be placed in a quoted Resource Graph string as it is.
func literal(kind, s string) error {
	if strings.ContainsAny(s, "'\"\\\n\r") {
		return fmt.Errorf("invalid %s %q", kind, s)
	}
	return nil
}

// Fired lists the alerts of one monitor service ("Health Model") that are currently fired and started at or after
// since, newest first, with TargetResource set.
func (c *Client) Fired(ctx context.Context, monitorService string, since time.Time) ([]Alert, error) {
	if err := literal("monitor service", monitorService); err != nil {
		return nil, err
	}
	query := strings.Join([]string{
		"alertsmanagementresources",
		"| where type =~ 'microsoft.alertsmanagement/alerts'",
		"| extend e = properties.essentials, c = properties.context",
		fmt.Sprintf("| where tostring(e.monitorService) == '%s' and tostring(e.monitorCondition) == 'Fired'", monitorService),
		fmt.Sprintf("| where todatetime(e.startDateTime) >= datetime(%s)", since.UTC().Format(time.RFC3339)),
		"| project fired = todatetime(e.startDateTime), resolved = todatetime(e.monitorConditionResolvedDateTime),",
		"entityName = tostring(c.entityName), entity = tostring(c.entityDisplayName), severity = tostring(e.severity),",
		"condition = tostring(e.monitorCondition), state = tostring(e.alertState), name, description = tostring(e.description), id, sourceCreatedId = tostring(e.sourceCreatedId),",
		"modelId = tostring(e.targetResource), tenantId",
		"| order by fired desc",
	}, " ")
	return azure.ResourceGraph[Alert](ctx, c.c, query)
}

// Since lists the alerts of one monitor service ("Health Model") that started at or after since, fired or resolved,
// newest first, with TargetResource set: the alerts of every resource the identity can read in one query (one request
// per 1000 alerts), for the caller to sort by target. cut says the answer ran past the pages one read follows: it has
// the newest alerts, not all.
func (c *Client) Since(ctx context.Context, monitorService string, since time.Time) (list []Alert, cut bool, err error) {
	if err := literal("monitor service", monitorService); err != nil {
		return nil, false, err
	}
	query := strings.Join([]string{
		"alertsmanagementresources",
		"| where type =~ 'microsoft.alertsmanagement/alerts'",
		"| extend e = properties.essentials, c = properties.context",
		fmt.Sprintf("| where tostring(e.monitorService) == '%s'", monitorService),
		fmt.Sprintf("| where todatetime(e.startDateTime) >= datetime(%s)", since.UTC().Format(time.RFC3339)),
		"| project fired = todatetime(e.startDateTime), resolved = todatetime(e.monitorConditionResolvedDateTime),",
		"entityName = tostring(c.entityName), entity = tostring(c.entityDisplayName), severity = tostring(e.severity),",
		"condition = tostring(e.monitorCondition), state = tostring(e.alertState), name, description = tostring(e.description), id, sourceCreatedId = tostring(e.sourceCreatedId),",
		"modelId = tostring(e.targetResource), tenantId",
		"| order by fired desc",
	}, " ")
	return azure.ResourceGraphPages[Alert](ctx, c.c, query)
}

// ForTarget lists the alerts raised on a resource (a health model) that started in [from, to], newest first;
// entityName, when set, keeps the alerts of one health model entity. The ID and the name must be validated by
// the caller; they are also checked here against characters that would end a quoted string.
func (c *Client) ForTarget(ctx context.Context, targetResource, entityName string, from, to time.Time) ([]Alert, error) {
	if err := literal("target resource", targetResource); err != nil {
		return nil, err
	}
	filter := ""
	if entityName != "" {
		if err := literal("entity name", entityName); err != nil {
			return nil, err
		}
		filter = fmt.Sprintf("| where tostring(c.entityName) == '%s'", entityName)
	}
	query := strings.Join([]string{
		"alertsmanagementresources",
		"| where type =~ 'microsoft.alertsmanagement/alerts'",
		"| extend e = properties.essentials, c = properties.context",
		targetFilter(targetResource),
		filter,
		fmt.Sprintf("| where todatetime(e.startDateTime) between (datetime(%s) .. datetime(%s))", from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339)),
		"| project fired = todatetime(e.startDateTime), resolved = todatetime(e.monitorConditionResolvedDateTime),",
		"entityName = tostring(c.entityName), entity = tostring(c.entityDisplayName), severity = tostring(e.severity),",
		"condition = tostring(e.monitorCondition), state = tostring(e.alertState), name, description = tostring(e.description), id, sourceCreatedId = tostring(e.sourceCreatedId), modelId = tostring(e.targetResource), tenantId",
		"| order by fired desc",
	}, " ")
	return azure.ResourceGraph[Alert](ctx, c.c, query)
}

// targetFilter keeps the alerts raised on the model, or on a model of its name in its subscription: Azure names a moved
// model by its old resource group, and the caller decides which of those alerts are the model's. A target that isn't
// a health model's ID matches by the whole ID.
func targetFilter(target string) string {
	t := strings.ToLower(target)
	p := strings.Split(t, "/")
	if len(p) != 9 || p[1] != "subscriptions" || p[7] != "healthmodels" {
		return fmt.Sprintf("| where tolower(tostring(e.targetResource)) == '%s'", t)
	}
	return fmt.Sprintf("| where tolower(tostring(e.targetResource)) == '%s' or (tolower(tostring(e.targetResource)) startswith '/subscriptions/%s/' and tolower(tostring(e.targetResource)) endswith '/providers/microsoft.cloudhealth/healthmodels/%s')", t, p[2], p[8])
}

// alertIDPattern is an alert's ID: Resource Graph returns it under the alert's target resource
// (/subscriptions/{sub}/resourceGroups/…/providers/Microsoft.AlertsManagement/alerts/{guid}), the Alerts
// Management API under the subscription. The scope between them is plain ARM path segments.
var alertIDPattern = regexp.MustCompile(`(?i)^/subscriptions/([0-9a-f-]{36})((?:/[a-z0-9._()-]+)*?)/providers/Microsoft\.AlertsManagement/alerts/([0-9a-f-]{36})$`)

// Path is the alert's ARM path under its target resource, as the ID names it: Azure checks the identity's roles at
// that scope, so roles on the health model's resource group are enough. Built only from the validated subscription,
// scope segments (no "." or "..") and GUID, so a request can't reach any other ARM path.
func Path(id string) (string, bool) {
	m := alertIDPattern.FindStringSubmatch(id)
	if m == nil {
		return "", false
	}
	for _, seg := range strings.Split(m[2], "/") {
		if seg == "." || seg == ".." {
			return "", false
		}
	}
	return "/subscriptions/" + m[1] + m[2] + "/providers/Microsoft.AlertsManagement/alerts/" + m[3], true
}

// Get reads one alert (Alerts_GetById).
func (c *Client) Get(ctx context.Context, id string) (Details, error) {
	path, ok := Path(id)
	if !ok {
		return Details{}, fmt.Errorf("not an Azure Monitor alert ID")
	}
	var resp struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Properties struct {
			Essentials struct {
				TargetResource   string `json:"targetResource"`
				MonitorService   string `json:"monitorService"`
				AlertState       string `json:"alertState"`
				MonitorCondition string `json:"monitorCondition"`
				Severity         string `json:"severity"`
				Description      string `json:"description"`
			} `json:"essentials"`
		} `json:"properties"`
	}
	if err := c.c.Do(ctx, http.MethodGet, path+"?api-version="+APIVersion, nil, &resp); err != nil {
		return Details{}, err
	}
	e := resp.Properties.Essentials
	return Details{ID: resp.ID, Name: resp.Name, TargetResource: e.TargetResource, MonitorService: e.MonitorService,
		State: e.AlertState, Condition: e.MonitorCondition, Severity: e.Severity, Description: e.Description}, nil
}

// ChangeState sets an alert's state (Alerts_ChangeState: POST …/changestate?api-version=…&newState=…, no body).
// This is a write; the caller decides which alerts may be changed.
func (c *Client) ChangeState(ctx context.Context, id, newState string) error {
	path, ok := Path(id)
	if !ok {
		return fmt.Errorf("not an Azure Monitor alert ID")
	}
	switch newState {
	case StateNew, StateAcknowledged, StateClosed:
	default:
		return fmt.Errorf("invalid alert state %q", newState)
	}
	return c.c.Do(ctx, http.MethodPost, path+"/changestate?api-version="+APIVersion+"&newState="+newState, nil, nil)
}
