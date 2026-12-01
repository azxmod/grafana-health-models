package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card/cardtest"
)

func testPoster(url string) (*poster, *bytes.Buffer, *[]time.Duration) {
	var out bytes.Buffer
	var slept []time.Duration
	return &poster{url: url, auth: "Basic x", modelID: "/m/example-shop", client: http.DefaultClient,
		sleep: func(d time.Duration) { slept = append(slept, d) }, out: &out, log: io.Discard}, &out, &slept
}

// A 503 (the images aren't ready) is posted again after the check interval, as Grafana does.
func TestSendRetriesWhileTheAppRendersImages(t *testing.T) {
	var bodies []card.Payload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p card.Payload
		json.NewDecoder(r.Body).Decode(&p)
		bodies = append(bodies, p)
		if r.URL.Path != notifyPath || r.Header.Get("Authorization") != "Basic x" {
			t.Errorf("request: %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		if len(bodies) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()
	p, out, slept := testPoster(srv.URL)
	if err := p.send(cardtest.Spec{Kind: "firing", Entity: "checkout"}); err != nil {
		t.Fatal(err)
	}
	if len(bodies) != 3 || len(*slept) != 2 || (*slept)[0] != retryEvery || !strings.Contains(out.String(), "firing checkout: posted (HTTP 200)") ||
		!strings.Contains(out.String(), "2 retries") {
		t.Errorf("%d posts, slept %v, %q", len(bodies), *slept, out)
	}
	if bodies[0].Alerts[0].Labels["entity"] != "checkout" || bodies[0].ExternalURL != srv.URL+"/" {
		t.Errorf("body: %+v", bodies[0])
	}
}

func TestSendFailsOnOtherErrorsAndPrintsJSON(t *testing.T) {
	code := http.StatusBadGateway
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) }))
	defer srv.Close()
	p, _, _ := testPoster(srv.URL)
	if err := p.send(cardtest.Spec{Kind: "firing", Entity: "checkout"}); err == nil || !strings.Contains(err.Error(), "HTTP 502") {
		t.Errorf("err = %v", err)
	}
	code, p.json = http.StatusOK, true
	var out bytes.Buffer
	p.out = &out
	if err := p.send(cardtest.Spec{Kind: "resolved", Entity: "search"}); err != nil {
		t.Fatal(err)
	}
	var r result
	if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.Status != 200 || r.Group != "test|/m/example-shop|search" || r.Kind != "resolved" {
		t.Errorf("%v %+v", err, r)
	}
}

func TestDemoPostsTheSetOldestFirst(t *testing.T) {
	var kinds []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p card.Payload
		json.NewDecoder(r.Body).Decode(&p)
		a := p.Alerts[0]
		kinds = append(kinds, p.Status+" "+a.Labels["entity"]+" "+a.Labels["state"])
		if a.Labels["demo"] == "" || a.Labels["test"] != "" {
			t.Errorf("labels %v", a.Labels)
		}
	}))
	defer srv.Close()
	p, _, _ := testPoster(srv.URL)
	if err := p.demo(); err != nil {
		t.Fatal(err)
	}
	want := "firing reporting Degraded|resolved reporting Degraded|firing catalog-api Degraded|resolved catalog-api Degraded|" +
		"firing queue Unhealthy|resolved queue Unhealthy|firing web Unhealthy|resolved web Unhealthy|" +
		"firing orders-api Degraded|resolved orders-api Degraded|firing search Degraded|firing checkout Unhealthy"
	if got := strings.Join(kinds, "|"); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestArguments(t *testing.T) {
	for args, want := range map[string]string{
		"":                 "say what to post",
		"bogus":            `unknown kind "bogus"`,
		"firing -entity x": `unknown entity "x"`,
		"firing resolved":  "unexpected argument",
	} {
		err := run(strings.Fields(args), io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", args, err, want)
		}
	}
	// -h is no error, and lists the options
	var help bytes.Buffer
	if err := run([]string{"-h"}, io.Discard, &help); err != nil || !strings.Contains(help.String(), "-grafana-alert") {
		t.Errorf("%v %q", err, help.String())
	}
}
