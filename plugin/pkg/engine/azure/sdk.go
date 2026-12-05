package azure

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/arm"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/cloud"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/runtime"
)

const (
	resourceGraphPath = "/providers/Microsoft.ResourceGraph/resources?api-version=2022-10-01"
	// maxGraphPages guards against a server that keeps returning tokens.
	maxGraphPages = 50
)

// ARMOptions are the options for a client of Microsoft's Go SDK (azure-sdk-for-go, sdk/resourcemanager/…). Its
// requests go through this client's HTTP client, which already authenticates (managed identity,
// workload identity or client secret, with the allowed endpoints and the rate-limit session), so the SDK gets no
// credential of its own: create its clients with a nil credential and its bearer policy adds nothing. The cloud's
// Resource Manager endpoint is the client's. Resource provider registration is off: it would register providers in
// the subscription, a write. The SDK's own retry policy stays on (3 retries on 429 and 5xx, honoring Retry-After),
// and Do isn't involved, so a call is never retried twice.
func (c *Client) ARMOptions() *arm.ClientOptions {
	return &arm.ClientOptions{
		ClientOptions: policy.ClientOptions{
			Transport: c.http,
			Cloud: cloud.Configuration{Services: map[cloud.ServiceName]cloud.ServiceConfiguration{
				cloud.ResourceManager: {Endpoint: c.baseURL, Audience: c.baseURL},
			}},
			Retry: policy.RetryOptions{MaxRetries: maxRetries, RetryDelay: c.retryDelay, MaxRetryDelay: c.retryDelay},
		},
		DisableRPRegistration: true,
	}
}

// SDKError turns what a call through the SDK returns into what the rest of the plugin reads: an Azure error
// response becomes an *Error (its status, code and message, as Do's), and any failure of a call to Azure is a
// downstream error, a timeout too. A canceled context passes through: the caller gave up, Azure did nothing wrong.
func SDKError(err error) error {
	if err == nil {
		return nil
	}
	var respErr *azcore.ResponseError
	if errors.As(err, &respErr) && respErr.RawResponse != nil {
		body, _ := runtime.Payload(respErr.RawResponse)
		return remote(parseError(respErr.StatusCode, body))
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	return remote(err)
}

// ResourceGraph runs a read-only Resource Graph query, following $skipToken, and decodes each row of the result
// (objectArray format) into T. An answer that runs past maxGraphPages is the first pages, not an error: use
// ResourceGraphPages to know.
func ResourceGraph[T any](ctx context.Context, c *Client, query string) ([]T, error) {
	rows, _, err := ResourceGraphPages[T](ctx, c, query)
	return rows, err
}

// ResourceGraphPages is ResourceGraph that also says whether the answer was cut: more pages were left when maxGraphPages
// was reached. The cut is counted in the read counts (Diagnostics), never silent.
func ResourceGraphPages[T any](ctx context.Context, c *Client, query string) (rows []T, cut bool, err error) {
	body := map[string]any{"query": query, "options": map[string]any{"$top": 1000, "resultFormat": "objectArray"}}
	for page := 0; page < maxGraphPages; page++ {
		var resp struct {
			Data      []T    `json:"data"`
			SkipToken string `json:"$skipToken"`
		}
		if err := c.Do(ctx, http.MethodPost, resourceGraphPath, body, &resp); err != nil {
			return nil, false, err
		}
		rows = append(rows, resp.Data...)
		if resp.SkipToken == "" {
			return rows, false, nil
		}
		body["options"] = map[string]any{"$top": 1000, "resultFormat": "objectArray", "$skipToken": resp.SkipToken}
	}
	c.countCut()
	return rows, true, nil
}

// countCut counts an answer that was cut at maxGraphPages as a failed read of its own kind, for Diagnostics.
func (c *Client) countCut() {
	if c.obs != nil {
		c.obs.count("Resource Graph answer cut at "+strconv.Itoa(maxGraphPages)+" pages", false, true, false, 0)
	}
}
