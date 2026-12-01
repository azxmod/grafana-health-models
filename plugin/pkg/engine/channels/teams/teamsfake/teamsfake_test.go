package teamsfake

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azxmod/grafana-health-models/pkg/engine/channels/teams/connector"
)

func do(t *testing.T, method, url, body string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(method, url, strings.NewReader(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

// The fake answers the bot's three calls, records them, serves the record and resets it.
func TestRecordsAndServesTheCalls(t *testing.T) {
	srv := httptest.NewServer(New())
	defer srv.Close()
	params := `{"isGroup":true,"activity":{"text":"a"},"channelData":{"channel":{"id":"c1"}}}`
	resp, body := do(t, "POST", srv.URL+"/x/"+connector.Conversations, params)
	var ref connector.ResourceResponse
	if err := json.Unmarshal([]byte(body), &ref); err != nil || resp.StatusCode != 200 || ref.ID != "c1;messageid=1" || ref.ActivityID != "1" {
		t.Fatalf("post: %d %s", resp.StatusCode, body)
	}
	path := srv.URL + "/x/" + connector.ActivityPath(ref.ID, ref.ActivityID)
	if resp, body = do(t, "PUT", path, `{"text":"b"}`); resp.StatusCode != 200 {
		t.Fatalf("update: %d %s", resp.StatusCode, body)
	}
	if resp, body = do(t, "POST", path, `{"text":"c"}`); resp.StatusCode != 200 || !strings.Contains(body, `"id":"1.r3"`) {
		t.Fatalf("reply: %d %s", resp.StatusCode, body)
	}
	if resp, _ = do(t, "PUT", srv.URL+"/x/"+connector.ActivityPath(ref.ID, "9"), `{}`); resp.StatusCode != 404 {
		t.Errorf("update of an unknown message: %d, want 404", resp.StatusCode)
	}
	_, body = do(t, "GET", srv.URL+"/_fake/activities", "")
	var recs []Record
	if err := json.Unmarshal([]byte(body), &recs); err != nil || len(recs) != 3 ||
		recs[0].Kind != KindPost || recs[1].Kind != KindUpdate || recs[2].Kind != KindReply || recs[2].ReplyTo != "1" ||
		string(recs[1].Activity) != `{"text":"b"}` {
		t.Fatalf("records: %v, %s", err, body)
	}
	do(t, "DELETE", srv.URL+"/_fake/activities", "")
	if _, body = do(t, "GET", srv.URL+"/_fake/activities", ""); strings.TrimSpace(body) != "[]" {
		t.Errorf("after reset: %s", body)
	}
}

func TestRefusesAMissingToken(t *testing.T) {
	f := New()
	f.Token = "tok"
	srv := httptest.NewServer(f)
	defer srv.Close()
	if resp, _ := do(t, "POST", srv.URL+"/"+connector.Conversations, `{}`); resp.StatusCode != 401 {
		t.Errorf("status %d, want 401", resp.StatusCode)
	}
}
