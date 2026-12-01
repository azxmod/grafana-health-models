package resourcetypes

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	// APIVersion and Kind identify a catalog file, as the custom models' files do.
	APIVersion = "healthmodels.azxmod.github.io/v1"
	Kind       = "ResourceTypes"
)

// The catalogs' names: the three providers' and the organization's own.
const (
	Azure  = "azure"
	AWS    = "aws"
	GCP    = "gcp"
	Custom = "custom"
)

// Names are the catalogs' names, in the order the page shows them.
var Names = []string{Azure, AWS, GCP, Custom}

// CatalogOf is the catalog a type belongs to, by the identifier's shape: Publisher.Service/type[/subtype] is
// Azure, AWS::Service::Resource is AWS, <service>.googleapis.com/Type is GCP, anything else is Custom.
func CatalogOf(t string) string {
	t = strings.TrimSpace(t)
	if len(t) > 5 && strings.EqualFold(t[:5], "aws::") {
		return AWS
	}
	first, rest, hasSlash := strings.Cut(t, "/")
	switch {
	case !hasSlash || rest == "":
		return Custom
	case strings.HasSuffix(strings.ToLower(first), ".googleapis.com"):
		return GCP
	case strings.Contains(first, ".") && !strings.HasPrefix(first, ".") && !strings.HasSuffix(first, ".") && !strings.ContainsAny(first, " \t"):
		return Azure
	}
	return Custom
}

// Hint says on which tab a type belongs ("an Azure type: edit it on the Azure tab").
func Hint(t string) string {
	switch CatalogOf(t) {
	case Azure:
		return "an Azure type: edit it on the Azure tab"
	case AWS:
		return "an AWS type: edit it on the AWS tab"
	case GCP:
		return "a GCP type: edit it on the GCP tab"
	}
	return "a custom type: edit it on the Custom tab"
}

// Catalog is a list of resource types with their names and icons.
type Catalog struct {
	APIVersion string `yaml:"apiVersion" json:"apiVersion"`
	Kind       string `yaml:"kind" json:"kind"`
	// Name is the catalog's name: azure, aws, gcp or custom
	Name  string `yaml:"name" json:"name"`
	Types []Type `yaml:"types" json:"types"`
}

// Type is one resource type.
type Type struct {
	// Type is the type as its provider names it: Microsoft.Web/sites, AWS::Lambda::Function; compared ignoring case
	Type string `yaml:"type" json:"type"`
	// Name is what the cards call it
	Name string `yaml:"name,omitempty" json:"name,omitempty"`
	// Icon is a Grafana icon name, one of Icons; empty: the card keeps the kind's icon
	Icon string `yaml:"icon,omitempty" json:"icon,omitempty"`
	// Hidden marks a shipped type the organization hides: the fallback name and no icon; only Type is needed
	Hidden bool `yaml:"hidden,omitempty" json:"hidden,omitempty"`
}

// Key is the type compared ignoring case and surrounding spaces.
func (t Type) Key() string { return strings.ToLower(strings.TrimSpace(t.Type)) }

// Parse reads and validates one catalog file.
func Parse(r io.Reader) (Catalog, error) {
	var c Catalog
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return c, err
	}
	return c, c.Validate()
}

// Validate reports every problem of the file, one per line (Problems).
func (c Catalog) Validate() error {
	if ps := c.Problems(); len(ps) > 0 {
		return errors.New(strings.Join(ps, "\n"))
	}
	return nil
}

// Problems are a wrong header or name, a row without a type or a name (a hidden row needs only the type), a duplicate
// type (ignoring case), an unknown icon and a type that belongs to another catalog, each naming its row.
func (c Catalog) Problems() []string {
	var out []string
	if c.APIVersion != APIVersion || c.Kind != Kind {
		out = append(out, fmt.Sprintf("apiVersion %q kind %q: want %s and %s", c.APIVersion, c.Kind, APIVersion, Kind))
	}
	known := slices.Contains(Names, c.Name)
	if !known {
		out = append(out, fmt.Sprintf("name %q: want one of %s", c.Name, strings.Join(Names, ", ")))
	}
	seen := map[string]bool{}
	for i, t := range c.Types {
		if t.Key() == "" {
			out = append(out, fmt.Sprintf("types[%d]: type is required", i))
			continue
		}
		row := fmt.Sprintf("types[%d] %s", i, strings.TrimSpace(t.Type))
		switch {
		case t.Hidden && c.Name == Custom:
			out = append(out, row+": custom types can't be hidden; delete the row")
		case strings.TrimSpace(t.Name) == "" && !t.Hidden:
			out = append(out, row+": name is required")
		case seen[t.Key()]:
			out = append(out, row+": listed twice")
		case t.Icon != "" && !slices.Contains(Icons, t.Icon):
			out = append(out, fmt.Sprintf("%s: unknown icon %q", row, t.Icon))
		}
		if known && CatalogOf(t.Type) != c.Name {
			out = append(out, row+": "+Hint(t.Type))
		}
		seen[t.Key()] = true
	}
	return out
}

//go:embed catalogs/*.yaml
var files embed.FS

// Shipped are the catalogs in the repo, in the order of Names.
func Shipped() []Catalog { return shipped }

// ShippedTypes are the shipped rows of a catalog (none for custom).
func ShippedTypes(name string) []Type {
	for _, c := range shipped {
		if c.Name == name {
			return c.Types
		}
	}
	return nil
}

var shipped = func() []Catalog {
	entries, err := files.ReadDir("catalogs")
	if err != nil {
		panic(err)
	}
	var out []Catalog
	for _, e := range entries {
		b, err := files.ReadFile("catalogs/" + e.Name())
		if err == nil {
			var c Catalog
			if c, err = Parse(bytes.NewReader(b)); err == nil {
				out = append(out, c)
				continue
			}
		}
		panic(fmt.Sprintf("resourcetypes: %s: %v", e.Name(), err)) // a test fails first
	}
	slices.SortFunc(out, func(a, b Catalog) int { return slices.Index(Names, a.Name) - slices.Index(Names, b.Name) })
	return out
}()
