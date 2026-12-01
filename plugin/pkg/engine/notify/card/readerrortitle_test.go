package card

import "testing"

// The pages and the timeline name a read error "Can't read Azure", with the datasource's name when there are several.
func TestReadErrorTitle(t *testing.T) {
	a := Alert{Annotations: map[string]string{}}
	if got := ReadErrorTitle(a); got != "Can't read Azure" {
		t.Errorf("title = %q", got)
	}
	a.Annotations["datasource"] = "Tenant B"
	if got := ReadErrorTitle(a); got != "Can't read Azure (Tenant B)" {
		t.Errorf("title with a datasource = %q", got)
	}
}
