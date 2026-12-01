package grafana

import (
	"testing"
	"time"
)

func TestParseIntervals(t *testing.T) {
	if iv := ParseIntervals("10s"); iv.Check != 10*time.Second {
		t.Errorf("10s = %+v", iv)
	}
	if iv := ParseIntervals("7m"); iv != DefaultIntervals() {
		t.Errorf("none and unknown = %+v; want the defaults", iv)
	}
}
