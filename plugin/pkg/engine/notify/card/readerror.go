package card

import (
	"regexp"
	"strings"
)

// The plain sentences for why Grafana can't read Azure (ReadErrorCause); ReadErrorHeading is also the card's heading.
const (
	ReadErrorHeading = "Grafana can't read Azure"
	causeSignIn      = "Grafana can't sign in to Azure"
	causePermission  = "Grafana has no permission to read Azure"
	causeReach       = "Grafana can't reach Azure"
)

var (
	signInError = regexp.MustCompile(`(?i)\btoken\b|credential|aadsts|invalid_client|invalid_grant|managed identity|failed to authenticate|authentication failed`)
	// Azure's AuthorizationFailed message ends "please refresh your credentials", so it is told before sign in
	authorizationError = regexp.MustCompile(`(?i)authorizationfailed|does not have authorization`)
	permissionError    = regexp.MustCompile(`(?i)\b(401|403)\b|unauthorized|forbidden|authorizationfailed|does not have authorization`)
	reachError         = regexp.MustCompile(`(?i)timeout|timed out|deadline exceeded|no such host|dial tcp|connection refused|connection reset|` +
		`\bEOF\b|(?:status|http|code)[ :=]*5\d\d|\b5\d\d (?:internal|bad gateway|service unavailable|gateway timeout)|service unavailable`)
	queryPrefix = regexp.MustCompile(`^\[sse\.dataQueryError\] failed to execute query \[\w+\]: `)
	scheme      = regexp.MustCompile(`(?i)\bhttps?://`)
)

// ReadErrorCause is the one plain sentence for what Grafana's read error says, the same in the card, its thread and the
// email. A token or credential failure (sign in) is told before a permission or a network one, because a failed token
// request often carries the network error of the request.
func ReadErrorCause(raw string) string {
	switch {
	case authorizationError.MatchString(raw):
		return causePermission
	case signInError.MatchString(raw):
		return causeSignIn
	case permissionError.MatchString(raw):
		return causePermission
	case reachError.MatchString(raw):
		return causeReach
	}
	return ReadErrorHeading
}

// ReadErrorSource is what the "can't read" card says Grafana can't read.
const ReadErrorSource = "Azure"

// ReadErrorTitle is how the pages and the timeline name a read error: "Can't read Azure", with the datasource's name
// when there are several ("Can't read Azure (Tenant B)").
func ReadErrorTitle(a Alert) string {
	return "Can't read " + ReadErrorSource + datasourceNote(a)
}

// ReadErrorModel is the model ID the alert timeline keeps a read error's events under: a read error is of no model, its
// events are of the datasource (the entity is the card's group, one per datasource).
const ReadErrorModel = "datasource-error"

// ReadErrorCauseOf is the cause sentence of a payload whose lead alert is the firing read error, else "".
func ReadErrorCauseOf(p Payload) string {
	lead, firing := p.Lead()
	if !firing || lead.Labels["alertname"] != "DatasourceError" {
		return ""
	}
	return ReadErrorCause(lead.Annotations["Error"])
}

// AgainLine is the thread line of a read error that fires again on its resolved card: "<cause> again" when the cause
// is the one the card had before (was), else the new cause as it is.
func AgainLine(line ThreadLine, was string) ThreadLine {
	if was != "" && line.Text == was {
		line.Text += " again"
	}
	return line
}

// ReadErrorDetail is Grafana's error as the card's Details show it: without the query's prefix, and its addresses
// without the scheme, so the chat doesn't turn them into links.
func ReadErrorDetail(raw string) string {
	return strings.TrimSpace(scheme.ReplaceAllString(queryPrefix.ReplaceAllString(strings.TrimSpace(raw), ""), ""))
}
