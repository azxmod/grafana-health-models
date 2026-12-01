package settingsfile

import "testing"

// A nested model's picker label ("<name> · in <model>") is not its name: the file finds it by the name.
func TestANestedModelIsFoundByItsNameNotItsPickerLabel(t *testing.T) {
	x := newFixture(t)
	x.models = append(x.models, [7]string{"custom/example-shop-payments", "example-shop-payments", "default", "", "custom", "", ""},
		[7]string{"custom/example-shop-cache", "example-shop-cache", "default", "", "custom", "", ""})
	x.labels = map[string]string{"custom/example-shop-payments": "example-shop-payments · in online-shop", "custom/example-shop-cache": "example-shop-cache · in 3 models"}
	x.write("models:\n  - name: example-shop-payments\n    owner: Platform team\n  - name: example-shop-cache\n    owner: Platform team\n")
	x.apply()
	if x.ops().ModelOf("custom/example-shop-payments").Owner != "2" || x.ops().ModelOf("custom/example-shop-cache").Owner != "2" || x.notes() != "" {
		t.Errorf("owners %q %q, notes %q", x.ops().ModelOf("custom/example-shop-payments").Owner, x.ops().ModelOf("custom/example-shop-cache").Owner, x.notes())
	}
}
