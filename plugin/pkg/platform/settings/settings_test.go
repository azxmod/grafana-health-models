package settings

import (
	"reflect"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify"
)

func TestParse(t *testing.T) {
	got := Parse(
		[]byte(`{"teamsBotAppId":" app ","teamsBotTenantId":"ten","imagesAccount":"acct","imagesContainer":"c"}`),
		map[string]string{"teamsBotAppSecret": "s", "imagesAccountKey": "k"})
	want := Connections{BotAppID: "app", BotTenantID: "ten", BotSecret: "s",
		Images: notify.ImagesStorage{Account: "acct", Container: "c", Key: "k"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, want %+v", got, want)
	}
	if got := Parse(nil, nil); !reflect.DeepEqual(got, Connections{}) {
		t.Errorf("empty settings: %+v", got)
	}
}
