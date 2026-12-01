package card

import (
	"strings"
	"testing"
)

func stateOf(labels map[string]string) cardState { return cardState{alert: Alert{Labels: labels}} }

// The card's Health model button is the model's page in the app, on its Graph, with the alert's entity picked: the
// model ID is one path segment (its slashes %2F, as the frontend's modelUrl writes it) and the entity the only parameter.
func TestModelPageLink(t *testing.T) {
	azure := "/subscriptions/0/resourceGroups/rg/providers/Microsoft.CloudHealth/healthmodels/shop"
	for _, c := range []struct {
		name   string
		labels map[string]string
		want   string
	}{
		{"an Azure resource ID", map[string]string{"model_id": azure, "entity": "checkout"},
			"http://g:3000/a/azxmod-healthmodels-app/models/%2Fsubscriptions%2F0%2FresourceGroups%2Frg%2Fproviders%2FMicrosoft.CloudHealth%2Fhealthmodels%2Fshop?entity=checkout"},
		{"a custom model ID", map[string]string{"model_id": "custom/online-shop", "entity": "web"},
			"http://g:3000/a/azxmod-healthmodels-app/models/custom%2Fonline-shop?entity=web"},
		{"an entity name with a space and a bar", map[string]string{"model_id": "custom/online-shop", "entity": "Order queue|2"},
			"http://g:3000/a/azxmod-healthmodels-app/models/custom%2Fonline-shop?entity=Order+queue%7C2"},
		{"the model's own root, no entity picked", map[string]string{"model_id": "custom/online-shop", "entity": "online-shop"},
			"http://g:3000/a/azxmod-healthmodels-app/models/custom%2Fonline-shop"},
		{"an ID with a space and a percent", map[string]string{"model_id": "custom/a b%1"},
			"http://g:3000/a/azxmod-healthmodels-app/models/custom%2Fa%20b%251"},
	} {
		if got := stateOf(c.labels).modelPageURL("http://g:3000/"); got != c.want {
			t.Errorf("%s:\n got  %s\n want %s", c.name, got, c.want)
		}
	}
	if got := stateOf(map[string]string{"entity": "web"}).modelPageURL("http://g:3000"); got != "" {
		t.Errorf("a card without a model has the link %q", got)
	}
}

// Every channel's button is that link: the first button of the card, and the follower's copy has it too.
func TestHealthModelButtonOpensTheModelPage(t *testing.T) {
	labels := map[string]string{"model_id": "custom/online-shop", "entity": "web"}
	want := "http://g:3000/a/azxmod-healthmodels-app/models/custom%2Fonline-shop?entity=web"
	for _, follow := range []bool{false, true} {
		s := stateOf(labels)
		if follow {
			s.follow = &Following{}
		}
		links := s.links("http://g:3000")
		if len(links) == 0 || links[0].title != "Health model" || links[0].url != want {
			t.Errorf("follow %v: first link %+v, want Health model at %s", follow, links, want)
		}
		for _, l := range links {
			if strings.Contains(l.url, "/d/azxmod-healthmodels-model") {
				t.Errorf("follow %v: %s still opens the dashboard", follow, l.title)
			}
		}
	}
}
