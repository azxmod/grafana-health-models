package settingsapi

import "testing"

// A nested model's picker label ("<name> · in <model>") is not its name: the PUT finds it by the name.
func TestANestedModelIsFoundByItsNameNotItsPickerLabel(t *testing.T) {
	x := newFixture(t)
	x.models = append(x.models, [7]string{"custom/example-shop-payments", "example-shop-payments", "default", "", "custom", "", ""},
		[7]string{"custom/example-shop-cache", "example-shop-cache", "default", "", "custom", "", ""})
	x.labels = map[string]string{"custom/example-shop-payments": "example-shop-payments · in online-shop", "custom/example-shop-cache": "example-shop-cache · in 3 models"}
	for _, name := range []string{"example-shop-payments", "example-shop-cache"} {
		x.must("PUT", "/models/"+name, `{"notifications":true}`, 200)
	}
	x.must("PUT", "/models/example-shop-payments%20%C2%B7%20in%20online-shop", `{"notifications":true}`, 404)
}
