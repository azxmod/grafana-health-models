package resourcetypes

import "testing"

func TestLookup(t *testing.T) {
	for armType, want := range map[string][2]string{
		"Microsoft.Storage/storageAccounts":         {"Storage account", "database"},
		"Microsoft.Sql/servers/databases":           {"SQL database", "database"},
		"Microsoft.Web/sites":                       {"App Service", "globe"},
		"microsoft.web/sites":                       {"App Service", "globe"},
		"Microsoft.Cache/redis":                     {"Redis cache", "bolt"},
		"Microsoft.Network/frontDoors":              {"Front Door", "compass"},
		"Microsoft.Network/privateEndpoints":        {"Private endpoint", ""},
		"Microsoft.Network/networkSecurityGroups":   {"Network security group", ""},
		"Microsoft.Network/virtualNetworks/subnets": {"Subnet", ""},
		"Microsoft.Network/publicIPAddresses":       {"Public IP address", ""},
		"AWS::Lambda::Function":                     {"Lambda function", "bolt"},
		"aws::s3::bucket":                           {"S3 bucket", "database"},
		"AWS::Glue::Crawlers":                       {"Crawler", ""},
		"":                                          {"", ""},
		"Microsoft.Web":                             {"", ""},
	} {
		if name, icon := Lookup(armType, nil); name != want[0] || icon != want[1] {
			t.Errorf("Lookup(%q) = %q, %q; want %q, %q", armType, name, icon, want[0], want[1])
		}
	}
}

func TestLookupOverEffectiveCatalogs(t *testing.T) {
	set := Build(map[string][]Type{
		Azure:  {{Type: "microsoft.web/sites", Name: "Web app", Icon: "rocket"}, {Type: "Microsoft.Cache/redis", Hidden: true}},
		Custom: {{Type: "shop/queue-worker", Name: "Worker", Icon: "envelope"}, {Type: "worker", Name: "Plain worker"}},
	})
	for typ, want := range map[string][2]string{
		"Microsoft.Web/sites":        {"Web app", "rocket"},
		"Microsoft.Cache/redis":      {"Redis", ""}, // hidden: the fallback, no icon
		"shop/queue-worker":          {"Worker", "envelope"},
		"WORKER":                     {"Plain worker", ""},
		"AWS::Lambda::Function":      {"Lambda function", "bolt"},
		"run.googleapis.com/Service": {"Cloud Run service", "layer-group"},
	} {
		if name, icon := Lookup(typ, set); name != want[0] || icon != want[1] {
			t.Errorf("Lookup(%q) = %q, %q; want %q, %q", typ, name, icon, want[0], want[1])
		}
	}
	if name, _ := Lookup("worker", nil); name != "" {
		t.Errorf("a one-segment unlisted type = %q", name)
	}
}
