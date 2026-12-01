package appdata

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestAFailedReadOfTheWindowsIsRemembered(t *testing.T) {
	r := &MaintenanceReader{cache: map[string]cachedWindows{"": {at: time.Now().Add(-5 * time.Second), err: errors.New("the app is down")}}}
	// Within 30 s the failure answers without asking the app again (no HTTP client is set: asking would panic)
	if _, err := r.Windows(context.Background(), ""); err == nil || err.Error() != "the app is down" {
		t.Errorf("err = %v", err)
	}
	r.cache[""] = cachedWindows{at: time.Now().Add(-time.Minute), err: errors.New("old")}
	if r.cache[""].fresh() {
		t.Error("a failure older than 30 s is still used")
	}
}
