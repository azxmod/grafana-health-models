package resourcetypes

import (
	"strings"
	"testing"
)

func TestShippedCatalogs(t *testing.T) {
	names := map[string]int{}
	for _, c := range Shipped() {
		if err := c.Validate(); err != nil {
			t.Errorf("%s: %v", c.Name, err)
		}
		names[c.Name] = len(c.Types)
	}
	if names["azure"] < 30 {
		t.Errorf("azure has %d types", names["azure"])
	}
	if n := names["aws"]; n < 20 || n > 30 {
		t.Errorf("aws has %d types, want 20 to 30", n)
	}
	if n := names["gcp"]; n < 20 || n > 30 {
		t.Errorf("gcp has %d types, want 20 to 30", n)
	}
}

func TestShippedTypesDontCollide(t *testing.T) {
	seen := map[string]string{}
	for _, c := range Shipped() {
		for _, ty := range c.Types {
			k := strings.ToLower(ty.Type)
			if other, ok := seen[k]; ok {
				t.Errorf("%s is in %s and %s", ty.Type, other, c.Name)
			}
			seen[k] = c.Name
		}
	}
}

func TestCatalogOf(t *testing.T) {
	for typ, want := range map[string]string{
		"Microsoft.Web/sites":             Azure,
		"microsoft.sql/servers/databases": Azure,
		"Datadog.Observability/monitors":  Azure,
		"contoso.shop/basket":             Azure,
		"AWS::Lambda::Function":           AWS,
		"aws::s3::bucket":                 AWS,
		"compute.googleapis.com/Instance": GCP,
		"Storage.GoogleAPIs.com/Bucket":   GCP,
		"shop/basket":                     Custom,
		"queue-worker":                    Custom,
		"Microsoft.Web":                   Custom,
		"Microsoft.Web/":                  Custom,
		"Foo::Bar":                        Custom,
		"":                                Custom,
		" Microsoft.Cache/redis ":         Azure,
		"my shop.x/y":                     Custom,
		"custom/aws/Lambda":               Custom,
		"container.googleapis.com/Cluster/nodePools": GCP,
	} {
		if got := CatalogOf(typ); got != want {
			t.Errorf("CatalogOf(%q) = %s, want %s", typ, got, want)
		}
	}
	for _, c := range Shipped() {
		for _, ty := range c.Types {
			if CatalogOf(ty.Type) != c.Name {
				t.Errorf("%s in %s has the shape of %s", ty.Type, c.Name, CatalogOf(ty.Type))
			}
		}
	}
}

func TestParseRejects(t *testing.T) {
	head := "apiVersion: healthmodels.azxmod.github.io/v1\nkind: ResourceTypes\nname: custom\n"
	for name, doc := range map[string]string{
		"duplicate":     head + "types:\n  - {type: A/b, name: One}\n  - {type: a/B, name: Two}\n",
		"unknown icon":  head + "types:\n  - {type: A/b, name: One, icon: nope}\n",
		"no name":       head + "types:\n  - {type: A/b}\n",
		"no type":       head + "types:\n  - {name: One}\n",
		"wrong kind":    "apiVersion: healthmodels.azxmod.github.io/v1\nkind: Other\nname: custom\ntypes: []\n",
		"unknown key":   head + "types:\n  - {type: A/b, name: One, color: red}\n",
		"unknown name":  strings.Replace(head, "custom", "oracle", 1) + "types: []\n",
		"another tab":   head + "types:\n  - {type: Microsoft.Web/sites, name: One}\n",
		"azure in aws":  strings.Replace(head, "custom", "aws", 1) + "types:\n  - {type: Microsoft.Web/sites, name: One}\n",
		"custom in gcp": strings.Replace(head, "custom", "gcp", 1) + "types:\n  - {type: shop/x, name: One}\n",
	} {
		if _, err := Parse(strings.NewReader(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Parse(strings.NewReader(strings.Replace(head, "custom", "azure", 1) + "types:\n  - {type: Microsoft.A/b, name: One, icon: cloud}\n  - {type: Microsoft.Cache/redis, hidden: true}\n")); err != nil {
		t.Errorf("valid catalog: %v", err)
	}
}

func TestProblemsNameEveryRowAndTheTab(t *testing.T) {
	c := Catalog{APIVersion: APIVersion, Kind: Kind, Name: Azure, Types: []Type{
		{Type: "Microsoft.Web/sites", Name: "A", Icon: "nope"},
		{Type: "AWS::S3::Bucket", Name: "B"},
		{Type: "Microsoft.Web/sites", Name: "C"},
	}}
	got := strings.Join(c.Problems(), "\n")
	for _, want := range []string{"types[0] Microsoft.Web/sites: unknown icon", "types[1] AWS::S3::Bucket: an AWS type: edit it on the AWS tab", "types[2] Microsoft.Web/sites: listed twice"} {
		if !strings.Contains(got, want) {
			t.Errorf("problems lack %q:\n%s", want, got)
		}
	}
}

// The icons of the kinds of model (the Models list's type icons and the heart of a model's root): a resource type
// with one would read as a model on the graph.
func TestShippedIconsAreNotModelIcons(t *testing.T) {
	for _, c := range Shipped() {
		for _, ty := range c.Types {
			switch ty.Icon {
			case "brackets-curly", "cloud", "heart-rate", "question-circle":
				t.Errorf("%s (%s) uses %s, the icon of a kind of model", ty.Type, c.Name, ty.Icon)
			}
		}
	}
}
