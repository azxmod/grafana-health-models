package azure

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/resourcemanager/cloudhealth/armcloudhealth"
)

// The SDK calls through the client's HTTP client with no credential of its own, never registers resource providers,
// and what it fails with reads like Do's errors.
func TestSDKThroughClient(t *testing.T) {
	var requests, auth atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Authorization") != "" {
			auth.Add(1)
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/entities/gone"):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"ResourceNotFound","message":"no such entity"}}`))
		case strings.HasSuffix(r.URL.Path, "/entities/busy"):
			w.WriteHeader(http.StatusConflict) // MissingSubscriptionRegistration would make the SDK register the provider
			_, _ = w.Write([]byte(`{"error":{"code":"MissingSubscriptionRegistration","message":"register"}}`))
		default:
			_, _ = w.Write([]byte(`{"name":"web","properties":{"healthState":"Healthy"}}`))
		}
	}))
	defer srv.Close()
	c := NewTestClient(srv.URL, srv.Client())
	f, err := armcloudhealth.NewClientFactory("00000000-0000-0000-0000-000000000000", nil, c.ARMOptions())
	if err != nil {
		t.Fatal(err)
	}
	entities := f.NewEntitiesClient()

	resp, err := entities.Get(context.Background(), "rg", "shop", "web", nil)
	if err != nil || *resp.Name != "web" {
		t.Fatalf("Get = %v, %v", resp.Name, err)
	}
	if auth.Load() != 0 {
		t.Error("the SDK added its own Authorization header")
	}

	_, err = entities.Get(context.Background(), "rg", "shop", "gone", nil)
	var armErr *Error
	err = SDKError(err)
	if !errors.As(err, &armErr) || armErr.Status != 404 || armErr.Code != "ResourceNotFound" || armErr.Message != "no such entity" {
		t.Errorf("err = %#v", err)
	}
	if !IsRemote(err) {
		t.Error("an Azure error isn't a downstream error")
	}

	before := requests.Load()
	if _, err = entities.Get(context.Background(), "rg", "shop", "busy", nil); err == nil {
		t.Fatal("want the 409")
	}
	if n := requests.Load() - before; n != 1 {
		t.Errorf("%d requests for one failed call: the SDK registered a provider or retried a 409", n)
	}
	if SDKError(nil) != nil || !errors.Is(SDKError(context.Canceled), context.Canceled) {
		t.Error("nil and a canceled context must pass through")
	}
}
