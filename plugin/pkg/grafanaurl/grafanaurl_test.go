package grafanaurl

import "testing"

func TestParse(t *testing.T) {
	ok := map[string]string{
		"":                         "",
		"  ":                       "",
		" http://localhost:3000/ ": "http://localhost:3000",
		"https://grafana.example":  "https://grafana.example",
		"http://10.0.0.4:3000/g/":  "http://10.0.0.4:3000/g",
	}
	for in, want := range ok {
		if got, err := Parse(in); err != nil || got != want {
			t.Errorf("Parse(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"localhost:3000", "ftp://h/", "http://", "http:///x", "http://u:p@h/", "http://u@h/", "http://h/?a=1", "http://h/?", "http://h/#x", "javascript:alert(1)", "http://h:bad/"} {
		if got, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) = %q, want an error", in, got)
		}
	}
}
