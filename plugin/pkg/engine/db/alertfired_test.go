package db

import (
	"context"
	"testing"
	"time"
)

// The Fired event written for an alert with no card is replaced by the posted card's (its image); one with an image stays.
func TestAFiredEventWithoutAnImageIsReplacedByTheCardsOwn(t *testing.T) {
	ctx := context.Background()
	d, err := Open(ctx, sqliteConfig(t))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	fired := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	add := func(image, detail string) {
		t.Helper()
		if err := d.AddAlertEvent(ctx, AlertEvent{Model: "m", Entity: "Checkout", Fired: fired, Key: "fired", At: fired, Kind: "fired", Actor: "grafana", Detail: detail, ImageID: image}); err != nil {
			t.Fatal(err)
		}
	}
	add("", `{"state":"Degraded"}`)
	add("img1", `{"state":"Degraded","cause":"x"}`)
	add("img2", `{"state":"Unhealthy"}`) // a retry after the image: the first with one stays
	got, err := d.AlertEvents(ctx, "m", "checkout", fired)
	if err != nil || len(got) != 1 || got[0].ImageID != "img1" || got[0].Detail != `{"state":"Degraded","cause":"x"}` {
		t.Fatalf("events %+v %v", got, err)
	}
}
