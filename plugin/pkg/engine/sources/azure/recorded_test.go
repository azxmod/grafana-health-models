package azurehm

// Shared by the replay tests (replay_test.go, always built) and the recorder (record_test.go, build tag "record"):
// the recordings' manifest, the anonymizer, and the key a request is matched by.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// recordedDir is where the recordings of one API version live.
func recordedDir(apiVersion string) string { return "testdata/recorded/" + apiVersion }

// manifest lists the recording's calls in the order they were made. Each response body is a file next to it.
type manifest struct {
	APIVersion string `json:"apiVersion"`
	// The API versions of the other services the package calls.
	ResourceHealthAPIVersion string `json:"resourceHealthApiVersion"`
	AlertsAPIVersion         string `json:"alertsApiVersion"`
	ResourceGraphAPIVersion  string `json:"resourceGraphApiVersion"`
	// RecordedOn is the day of the recording. Now is the clock the Service ran on: the tests use it too, so the
	// requests (time windows, query ranges) are the recorded ones.
	RecordedOn string    `json:"recordedOn"`
	Now        time.Time `json:"now"`
	// PageSize is the history page size the Service was recorded with (below the API's maximum, to get more pages).
	PageSize     int           `json:"pageSize"`
	Model        string        `json:"model"`
	Interactions []interaction `json:"interactions"`
}

type interaction struct {
	// Name is the file's name without ".json": the logical call it belongs to and a number.
	Name   string `json:"name"`
	Method string `json:"method"`
	// Path is the request's path and query, anonymized.
	Path string `json:"path"`
	// Request is the POST body, anonymized.
	Request json.RawMessage `json:"request,omitempty"`
	Status  int             `json:"status"`
}

// requestKey is what a request is matched with: method, path and query, and the body as compact JSON with its
// keys in sorted order (the SDK writes a body's keys in another order than a struct's; a changed value or key still
// changes the key).
func requestKey(method, pathAndQuery string, body []byte) string {
	canonical := ""
	if len(bytes.TrimSpace(body)) > 0 {
		var v any
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		if err := dec.Decode(&v); err == nil {
			if b, err := json.Marshal(v); err == nil {
				canonical = string(b)
			}
		} else {
			canonical = string(body)
		}
	}
	return method + " " + pathAndQuery + " " + canonical
}

var (
	guidPattern  = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	groupPattern = regexp.MustCompile(`(?i)/resourceGroups/([^/"\\\s?]+)`)
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+`)
)

// anonymizer replaces what identifies a tenant, consistently within one recording, so references between the files
// still match: every GUID (subscriptions, tenants, principals, alerts) becomes 00000000-0000-0000-0000-00000000000N
// in the order first seen, every resource group name rg-test (rg-test-2, … for further groups), every email address
// user@example.com. Model, entity and signal names stay.
type anonymizer struct {
	guids  map[string]string
	groups map[string]string // lower-case real name → fake name
}

func newAnonymizer() *anonymizer {
	return &anonymizer{guids: map[string]string{}, groups: map[string]string{}}
}

func (a *anonymizer) text(s string) string {
	for _, m := range groupPattern.FindAllStringSubmatch(s, -1) {
		if _, ok := a.groups[strings.ToLower(m[1])]; !ok {
			name := "rg-test"
			if len(a.groups) > 0 {
				name = fmt.Sprintf("rg-test-%d", len(a.groups)+1)
			}
			a.groups[strings.ToLower(m[1])] = name
		}
	}
	// Longest names first, so a name that contains another is replaced whole.
	names := make([]string, 0, len(a.groups))
	for r := range a.groups {
		names = append(names, r)
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	for _, r := range names {
		s = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(r)).ReplaceAllString(s, a.groups[r])
	}
	s = guidPattern.ReplaceAllStringFunc(s, func(g string) string {
		g = strings.ToLower(g)
		if f, ok := a.guids[g]; ok {
			return f
		}
		f := fmt.Sprintf("00000000-0000-0000-0000-%012d", len(a.guids)+1)
		a.guids[g] = f
		return f
	})
	return emailPattern.ReplaceAllString(s, "user@example.com")
}
