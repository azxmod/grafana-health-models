package settingsfile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"path"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/azxmod/grafana-health-models/pkg/engine/directory"
)

// Error is one problem of a file, with its place.
type Error struct {
	File string
	Line int
	Msg  string
}

func (e Error) Error() string { return Where{e.File, e.Line}.String() + ": " + e.Msg }

// EnvRef is a reference to the environment, the only form a secret takes in a file.
var EnvRef = regexp.MustCompile(`^\$[A-Za-z_][A-Za-z0-9_]*$`)

var yamlLine = regexp.MustCompile(`^line (\d+): `)

// Parse reads one file: its entries with their lines, or every error found. A file with an error gives no entries, so
// a half-read file is never applied.
func Parse(file string, data []byte) (Entries, []Error) {
	var f File
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		msg, line := strings.TrimPrefix(err.Error(), "yaml: "), 0
		if m := yamlLine.FindStringSubmatch(msg); m != nil {
			line, _ = strconv.Atoi(m[1])
			msg = msg[len(m[0]):]
		}
		return Entries{}, []Error{{File: file, Line: line, Msg: msg}}
	}
	teams, models := entryLines(data)
	var errs []Error
	var out Entries
	for i, t := range f.Teams {
		at := Where{file, lineOf(teams, i)}
		for _, m := range validateTeam(t) {
			errs = append(errs, Error{file, at.Line, fmt.Sprintf("teams[%d] %q: %s", i, t.Name, m)})
		}
		out.Teams = append(out.Teams, Placed[TeamEntry]{t, at})
	}
	for i, m := range f.Models {
		at := Where{file, lineOf(models, i)}
		for _, msg := range validateModel(m) {
			errs = append(errs, Error{file, at.Line, fmt.Sprintf("models[%d] %q: %s", i, m.Label(), msg)})
		}
		out.Models = append(out.Models, Placed[ModelEntry]{m, at})
	}
	if len(errs) > 0 {
		return Entries{}, errs
	}
	return out, nil
}

// Label is the entry's name, or its pattern.
func (m ModelEntry) Label() string {
	if m.Name != "" {
		return m.Name
	}
	return m.Match
}

func lineOf(lines []int, i int) int {
	if i < len(lines) {
		return lines[i]
	}
	return 0
}

// entryLines are the lines of the items of teams and models.
func entryLines(data []byte) (teams, models []int) {
	var root yaml.Node
	if yaml.Unmarshal(data, &root) != nil || len(root.Content) == 0 || root.Content[0].Kind != yaml.MappingNode {
		return nil, nil
	}
	m := root.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		var out *[]int
		switch m.Content[i].Value {
		case "teams":
			out = &teams
		case "models":
			out = &models
		default:
			continue
		}
		for _, item := range m.Content[i+1].Content {
			*out = append(*out, item.Line)
		}
	}
	return teams, models
}

func oneOf(field, v string, allowed []string) string {
	if v == "" {
		return ""
	}
	for _, a := range allowed {
		if v == a {
			return ""
		}
	}
	q := make([]string, len(allowed))
	for i, a := range allowed {
		q[i] = strconv.Quote(a)
	}
	return fmt.Sprintf("%s is %s, not %q", field, strings.Join(q, ", "), v)
}

func emptyList(field string, e *Entities) string {
	if e != nil && !e.All && len(e.Names) == 0 {
		return field + " is empty: name entities or write all"
	}
	return ""
}

func validateTeam(t TeamEntry) (out []string) {
	add := func(s string) {
		if s != "" {
			out = append(out, s)
		}
	}
	if strings.TrimSpace(t.Name) == "" {
		add("name is required")
	}
	if t.Email != nil {
		for _, a := range *t.Email {
			if p, err := mail.ParseAddress(a); err != nil || p.Address != strings.TrimSpace(a) {
				add(fmt.Sprintf("email: %q is not an email address", a))
			}
		}
	}
	if t.Group != "" && !directory.IsGroupID(t.Group) {
		add(fmt.Sprintf("group: %q is not an object ID (a GUID, as the group's page in Entra ID shows it)", t.Group))
	}
	if t.Workflow != "" && !EnvRef.MatchString(t.Workflow) {
		add("workflow is a reference to the environment, like $ENGINEERS_WORKFLOW_URL; the link is a secret and is not written in a file")
	}
	out = append(out, validateMentions(t.Mentions)...)
	for i, f := range t.Follows {
		if strings.TrimSpace(f.Model) == "" {
			add(fmt.Sprintf("follows[%d]: model is required", i))
		}
		add(oneOf(fmt.Sprintf("follows[%d].filter", i), f.Filter, Filters))
		add(oneOf(fmt.Sprintf("follows[%d].source", i), f.Source, Sources))
		add(emptyList(fmt.Sprintf("follows[%d].entities", i), f.Entities))
	}
	return out
}

func validateModel(m ModelEntry) (out []string) {
	add := func(s string) {
		if s != "" {
			out = append(out, s)
		}
	}
	switch {
	case m.Name == "" && m.Match == "":
		add("name or match is required")
	case m.Name != "" && m.Match != "":
		add("name and match can't both be set: name is one model, match a pattern")
	}
	if m.Match != "" {
		if _, err := path.Match(strings.ToLower(m.Match), ""); err != nil {
			add("match is not a pattern: " + err.Error())
		}
	}
	add(oneOf("source", m.Source, Sources))
	add(oneOf("alertsSource", m.AlertsSource, AlertSources))
	if m.AlertsSource == "azure" && m.Source == "custom" {
		add("a custom model always uses Grafana alerts: alertsSource can't be azure")
	}
	seen := map[string]bool{}
	for i, t := range m.Teams {
		at := fmt.Sprintf("teams[%d]", i)
		switch {
		case strings.TrimSpace(t.Team) == "":
			add(at + ": team is required")
		case seen[strings.ToLower(t.Team)]:
			add(fmt.Sprintf("%s: team %q is listed twice", at, t.Team))
		}
		seen[strings.ToLower(t.Team)] = true
		switch {
		case t.ActsOn == nil && t.Follows == nil:
			add(at + ": actsOn or follows is required")
		case t.ActsOn != nil && t.Follows != nil:
			add(at + ": actsOn and follows can't both be set: a team acts on or follows, not both")
		}
		if t.Filter != "" && t.Follows == nil {
			add(at + ": filter is for follows")
		}
		add(oneOf(at+".filter", t.Filter, Filters))
		add(emptyList(at+".actsOn", t.ActsOn))
		add(emptyList(at+".follows", t.Follows))
	}
	return out
}
