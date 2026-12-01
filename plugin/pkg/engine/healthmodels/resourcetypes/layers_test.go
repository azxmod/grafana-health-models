package resourcetypes

import (
	"reflect"
	"testing"
)

var shippedRows = []Type{
	{Type: "Microsoft.Web/sites", Name: "App Service", Icon: "cloud"},
	{Type: "Microsoft.Cache/redis", Name: "Redis cache", Icon: "bolt"},
	{Type: "Microsoft.Sql/servers", Name: "SQL server", Icon: "database"},
}

func TestEffective(t *testing.T) {
	got := Effective(shippedRows, []Type{
		{Type: "microsoft.web/sites", Name: "Web app", Icon: "rocket"},
		{Type: "Microsoft.Cache/redis", Hidden: true},
		{Type: "Microsoft.Foo/bars", Name: "Bar", Icon: "star"},
		{Type: "Microsoft.Gone/things", Hidden: true},
	})
	want := []Type{
		{Type: "Microsoft.Web/sites", Name: "Web app", Icon: "rocket"},
		{Type: "Microsoft.Cache/redis", Hidden: true},
		{Type: "Microsoft.Sql/servers", Name: "SQL server", Icon: "database"},
		{Type: "Microsoft.Foo/bars", Name: "Bar", Icon: "star"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("effective = %+v\nwant %+v", got, want)
	}
	if got := Effective(nil, []Type{{Type: "shop/x", Name: "X"}}); len(got) != 1 {
		t.Errorf("custom = %+v", got)
	}
}

func TestDiffAndCounts(t *testing.T) {
	file := []Type{
		{Type: "Microsoft.Web/sites", Name: "App Service", Icon: "cloud"}, // equal
		{Type: "Microsoft.Cache/redis", Name: "Cache", Icon: "bolt"},      // renamed
		{Type: "Microsoft.Sql/servers", Hidden: true},                     // hidden
		{Type: "Microsoft.New/things", Name: " Thing ", Icon: "star"},     // added
		{Type: "Microsoft.Never/shipped", Hidden: true},                   // a tombstone with nothing to hide
	}
	got, n := Diff(file, shippedRows)
	want := []Type{
		{Type: "Microsoft.Cache/redis", Name: "Cache", Icon: "bolt"},
		{Type: "Microsoft.Sql/servers", Hidden: true},
		{Type: "Microsoft.New/things", Name: "Thing", Icon: "star"},
	}
	if !reflect.DeepEqual(got, want) || n != (Counts{Renamed: 1, Added: 1, Hidden: 1, Equal: 1}) {
		t.Errorf("diff = %+v %+v", got, n)
	}
	// The effective rows of a download come back as no change
	if d, _ := Diff(Effective(shippedRows, got), shippedRows); !reflect.DeepEqual(d, got) {
		t.Errorf("uploading the effective rows changed the changes: %+v", d)
	}
	if d, _ := Diff(shippedRows, shippedRows); len(d) != 0 {
		t.Errorf("uploading the shipped rows = %+v", d)
	}
}

// A shipped row that changed after you edited it keeps your edit; once your edit equals the new shipped row it drops out.
func TestChangesAcrossAnUpgrade(t *testing.T) {
	mine := []Type{
		{Type: "Microsoft.Web/sites", Name: "Web app", Icon: "rocket"},
		{Type: "Microsoft.Sql/servers", Name: "SQL", Icon: "database"},
		{Type: "Microsoft.Cache/redis", Hidden: true},
	}
	upgraded := []Type{
		{Type: "Microsoft.Web/sites", Name: "Azure App Service", Icon: "cloud"}, // changed by the update
		{Type: "Microsoft.Sql/servers", Name: "SQL", Icon: "database"},          // now equal to the edit
		// Redis cache is gone from the list
	}
	eff := Effective(upgraded, mine)
	if eff[0].Name != "Web app" || eff[0].Icon != "rocket" || len(eff) != 2 {
		t.Errorf("effective = %+v", eff)
	}
	got := Changes(upgraded, mine)
	if len(got) != 1 || got[0].Type != "Microsoft.Web/sites" {
		t.Errorf("changes = %+v; want only the edit that still differs", got)
	}
}
