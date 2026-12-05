package dstest

import (
	"fmt"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// Col is the frame's column of that name, so a test reads what the frame says rather than where it put it. A frame
// without it fails the test with the names it has.
func Col(f *data.Frame, name string) *data.Field {
	if f == nil {
		panic("dstest.Col: no frame for column " + name)
	}
	if fl, _ := f.FieldByName(name); fl != nil {
		return fl
	}
	names := make([]string, len(f.Fields))
	for i, fl := range f.Fields {
		names[i] = fl.Name
	}
	panic(fmt.Sprintf("dstest.Col: frame %q has no column %q (it has %v)", f.Name, name, names))
}
