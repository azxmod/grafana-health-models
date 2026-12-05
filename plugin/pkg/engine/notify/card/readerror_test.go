package card

import (
	"strings"
	"testing"
	"time"
)

func TestReadErrorCause(t *testing.T) {
	for raw, want := range map[string]string{
		`[sse.dataQueryError] failed to execute query [A]: Post "https://management.azure.com/x": failed to retrieve Azure access token: connection refused`: "Grafana can't sign in to Azure",
		`ManagedIdentityCredential authentication failed`: "Grafana can't sign in to Azure",
		`AADSTS7000215: Invalid client secret`:            "Grafana can't sign in to Azure",
		`AuthorizationFailed: The client 'x' with object id 'y' does not have authorization to perform action 'Microsoft.CloudHealth/healthmodels/read' over scope '/subscriptions/z' or the scope is invalid. If access was recently granted, please refresh your credentials.`: "Grafana has no permission to read Azure",
		`unexpected status 403 Forbidden`:                             "Grafana has no permission to read Azure",
		`AuthorizationFailed: the client does not have authorization`: "Grafana has no permission to read Azure",
		`401 Unauthorized`: "Grafana has no permission to read Azure",
		`Post "https://management.azure.com": context deadline exceeded`: "Grafana can't reach Azure",
		`dial tcp: lookup management.azure.com: no such host`:            "Grafana can't reach Azure",
		`read: connection reset by peer`:                                 "Grafana can't reach Azure",
		`unexpected status 503 Service Unavailable`:                      "Grafana can't reach Azure",
		`something odd`: "Grafana can't read Azure",
		``:              "Grafana can't read Azure",
	} {
		if got := ReadErrorCause(raw); got != want {
			t.Errorf("ReadErrorCause(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestReadErrorDetail(t *testing.T) {
	raw := `[sse.dataQueryError] failed to execute query [A]: Post "https://management.azure.com/providers/Microsoft.ResourceGraph/resources?api-version=2022-10-01": failed to retrieve Azure access token`
	got := ReadErrorDetail(raw)
	want := `Post "management.azure.com/providers/Microsoft.ResourceGraph/resources?api-version=2022-10-01": failed to retrieve Azure access token`
	if got != want {
		t.Errorf("ReadErrorDetail = %q, want %q", got, want)
	}
}

func errorPayload(status, msg string) Payload {
	return Payload{Alerts: []Alert{{Status: status, Labels: map[string]string{"alertname": "DatasourceError"},
		Annotations: map[string]string{"Error": msg}, StartsAt: time.Date(2026, 10, 22, 9, 36, 0, 0, time.UTC)}}}
}

func TestErrorCardFiring(t *testing.T) {
	raw := `[sse.dataQueryError] failed to execute query [A]: Post "https://management.azure.com/p": failed to retrieve Azure access token`
	s := cardJSON(t, errorPayload("firing", raw), GraphImage{})
	for _, want := range []string{`"text":"Grafana can't read Azure"`, `"text":"Grafana can't sign in to Azure"`, `"name":"ErrorCircle"`,
		`"text":"Post \"management\\.azure\\.com/p\": failed to retrieve Azure access token"`, `"id":"details","isVisible":false`, `"title":"Details"`} {
		if !strings.Contains(s, want) {
			t.Errorf("card lacks %s:\n%s", want, s)
		}
	}
	for _, not := range []string{"PlugDisconnected", "sse.dataQueryError", "https://"} {
		if strings.Contains(s, not) {
			t.Errorf("card has %s:\n%s", not, s)
		}
	}
	// An error nothing classifies has no cause line that repeats the heading
	s = cardJSON(t, errorPayload("firing", "odd"), GraphImage{})
	if strings.Count(s, `"text":"Grafana can't read Azure"`) != 1 {
		t.Errorf("the heading is repeated:\n%s", s)
	}
}

func TestErrorThreadLineWhenItFiresAgain(t *testing.T) {
	now := time.Now()
	p := errorPayload("firing", "failed to retrieve Azure access token")
	line, _, ok := PhaseLine(p, "resolved", "", time.Time{}, now)
	if !ok || line.Text != "Grafana can't sign in to Azure" || line.Icon != "ErrorCircle" {
		t.Errorf("line = %+v, %v", line, ok)
	}
	if got := AgainLine(line, "Grafana can't sign in to Azure").Text; got != "Grafana can't sign in to Azure again" {
		t.Errorf("same cause: %q", got)
	}
	if got := AgainLine(line, "Grafana can't reach Azure").Text; got != "Grafana can't sign in to Azure" {
		t.Errorf("another cause: %q", got)
	}
	// The recovery says how long the outage lasted, from the card's opening
	line, _, ok = PhaseLine(errorPayload("resolved", ""), Phase(p), "", now.Add(-12*time.Minute), now)
	if !ok || line.Text != "Grafana reads Azure again after 12 min" {
		t.Errorf("line = %+v, %v", line, ok)
	}
}

func TestErrorEmailSaysTheCauseAndTheError(t *testing.T) {
	e := EmailMessage(Notice{Payload: errorPayload("firing", `[sse.dataQueryError] failed to execute query [A]: no such host`)})
	if !strings.Contains(e.Text, "Grafana can't reach Azure") || !strings.Contains(e.Text, "no such host") || strings.Contains(e.Text, "sse.dataQueryError") {
		t.Errorf("email text:\n%s", e.Text)
	}
}
