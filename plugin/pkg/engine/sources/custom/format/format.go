package format

import (
	"bytes"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The file format (docs/contributing/design/custom-health-models.md, "Definition"): one model per YAML file, in the Azure health model's
// schema, each signal a query on a Grafana datasource.
const (
	APIVersion = "healthmodels.azxmod.github.io/v1"
	Kind       = "HealthModel"
)

// Reducers reduce a signal's query result to one value; the first is the default.
var Reducers = []string{"last", "mean", "min", "max", "sum"}

const (
	// DefaultInterval is how often a signal without a refreshInterval runs, unless the app's setting says otherwise.
	DefaultInterval = time.Minute
	// MinInterval is the shortest refresh interval, a signal's own or the default.
	MinInterval = 10 * time.Second
	// MaxDefaultInterval is the longest default interval the app's setting accepts.
	MaxDefaultInterval = time.Hour
	minRefresh         = MinInterval
)

// ParseDefaultInterval reads the app's Evaluate signals every setting (a duration such as "30s" or "5m"); "" is
// DefaultInterval. It must be within [MinInterval, MaxDefaultInterval].
func ParseDefaultInterval(v string) (time.Duration, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return DefaultInterval, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < MinInterval || d > MaxDefaultInterval {
		return DefaultInterval, fmt.Errorf("%q should be a duration from %s to %s, such as 30s, 1m or 5m", v, MinInterval, MaxDefaultInterval)
	}
	return d, nil
}

// namePattern is the model's, entities' and signals' names: letters, digits, '-' and '_', starting and ending with
// a letter or digit, at most 64. They go into model IDs, URLs and variables as they are.
var namePattern = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9_-]{0,62}[a-zA-Z0-9])?$`)

// ValidName reports whether name is a valid model, entity or signal name (namePattern).
func ValidName(name string) bool { return namePattern.MatchString(name) }

// yamlLine is the line YAML errors start with.
var yamlLine = regexp.MustCompile(`^line (\d+): `)

// File is a model file as written.
type File struct {
	APIVersion    string             `yaml:"apiVersion"`
	Kind          string             `yaml:"kind"`
	Name          string             `yaml:"name"`
	Tags          map[string]string  `yaml:"tags"`
	Tenant        string             `yaml:"tenant"`
	Entities      []FileEntity       `yaml:"entities"`
	Relationships []FileRelationship `yaml:"relationships"`
}

type FileEntity struct {
	Name            string            `yaml:"name"`
	DisplayName     string            `yaml:"displayName"`
	Icon            string            `yaml:"icon"`
	ResourceType    string            `yaml:"resourceType"`
	Impact          string            `yaml:"impact"`
	HealthObjective *float64          `yaml:"healthObjective"`
	Tags            map[string]string `yaml:"tags"`
	Alerts          *FileAlerts       `yaml:"alerts"`
	Nests           *FileNests        `yaml:"nests"`
	Dependencies    *FileDependencies `yaml:"dependencies"`
	Signals         []FileSignal      `yaml:"signals"`
}

// FileAlerts are the alerts an entity raises, as an Azure entity's alerts: one per state. An entity without alerts
// doesn't alert.
type FileAlerts struct {
	Degraded  *FileAlert `yaml:"degraded"`
	Unhealthy *FileAlert `yaml:"unhealthy"`
}

type FileAlert struct {
	Severity string `yaml:"severity"`
}

// FileNests makes the entity nest another model: a custom one (its state is that model's root's, or the named
// entity's), or the root of a model of another source (Source: its key, such as azure; Model is its name there, or
// ModelID its ID).
type FileNests struct {
	Source  string `yaml:"source"`
	Model   string `yaml:"model"`
	ModelID string `yaml:"modelId"`
	Entity  string `yaml:"entity"`
}

type FileDependencies struct {
	AggregationType    string   `yaml:"aggregationType"`
	DegradedThreshold  *float64 `yaml:"degradedThreshold"`
	UnhealthyThreshold *float64 `yaml:"unhealthyThreshold"`
	Unit               string   `yaml:"unit"`
	IgnoreUnknown      *bool    `yaml:"ignoreUnknown"`
}

type FileSignal struct {
	Name            string          `yaml:"name"`
	DisplayName     string          `yaml:"displayName"`
	Datasource      *FileDatasource `yaml:"datasource"`
	Query           map[string]any  `yaml:"query"`
	Reducer         string          `yaml:"reducer"`
	DataUnit        string          `yaml:"dataUnit"`
	RefreshInterval string          `yaml:"refreshInterval"`
	EvaluationRules struct {
		DegradedRule  *FileRule `yaml:"degradedRule"`
		UnhealthyRule *FileRule `yaml:"unhealthyRule"`
	} `yaml:"evaluationRules"`
}

type FileDatasource struct {
	Type string `yaml:"type"`
	UID  string `yaml:"uid"`
}

type FileRule struct {
	Operator  string   `yaml:"operator"`
	Threshold *float64 `yaml:"threshold"`
}

type FileRelationship struct {
	Parent string `yaml:"parent"`
	Child  string `yaml:"child"`
}

// Error is one problem in a file: the file, the line (0 when unknown), the path to the value
// ("entities[1].signals[0].evaluationRules") and what's wrong.
type Error struct {
	File string
	Line int
	Path string
	Msg  string
}

func (e Error) Error() string {
	var b strings.Builder
	b.WriteString(e.File)
	if e.Line > 0 {
		b.WriteString(":" + strconv.Itoa(e.Line))
	}
	if e.Path != "" {
		b.WriteString(": " + e.Path)
	}
	return b.String() + ": " + e.Msg
}

// Model is a loaded model: what the source serves.
type Model struct {
	File string
	// API is a model made through the API (custom.Stored), not read from a file
	API           bool
	Model         healthmodels.Model
	Entities      []healthmodels.Entity
	Relationships []healthmodels.Relationship
}

// Entity is the model's entity with that name (a copy), or an error saying the model has none.
func (m *Model) Entity(name string) (*healthmodels.Entity, error) {
	for _, e := range m.Entities {
		if e.Name == name {
			return &e, nil
		}
	}
	return nil, fmt.Errorf("health model %q has no entity %q", m.Model.Name, name)
}

// Parse reads and validates one model file (name is its path, for the errors). It returns the model, or every
// error found, each with its line and path.
func Parse(name string, data []byte) (*Model, []Error) {
	p := &parser{file: name, lines: map[string]int{}}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil && err != io.EOF {
		return nil, []Error{p.yamlError(err)}
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, []Error{{File: name, Msg: "the file is empty"}}
	}
	// One model per file: a second document is a mistake, not a second model
	var next yaml.Node
	if err := dec.Decode(&next); err != io.EOF {
		if err != nil {
			return nil, []Error{p.yamlError(err)}
		}
		return nil, []Error{{File: name, Line: next.Line, Msg: "a second YAML document: one model per file"}}
	}
	root := doc.Content[0]
	// The structure first (unknown fields, a list where a mapping belongs, text for a number), so the decode
	// can't fail on it and every error has a path
	p.check(root, reflect.TypeOf(File{}), "")
	if len(p.errs) > 0 {
		return nil, p.errs
	}
	var f File
	if err := root.Decode(&f); err != nil {
		return nil, []Error{p.yamlError(err)}
	}
	m := p.validate(&f)
	if len(p.errs) > 0 {
		return nil, p.errs
	}
	return m, nil
}

// Prefix starts every custom model's ID: custom/<name>.
const Prefix = "custom/"
