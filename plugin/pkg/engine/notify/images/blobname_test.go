package images

import (
	"testing"
	"time"
)

func TestBlobName(t *testing.T) {
	got := blobName("online shop", "orders/api", "light", time.Date(2026, 10, 22, 9, 36, 5, 120e6, time.UTC))
	if want := "2026-10-22/online-shop-orders-api-093605.120-light.png"; got != want {
		t.Errorf("blobName = %q, want %q", got, want)
	}
}
