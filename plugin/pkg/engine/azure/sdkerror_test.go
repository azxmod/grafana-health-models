package azure

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

// A timeout of a call through the SDK is Azure's failure (a downstream error); a canceled context is the caller's.
func TestSDKErrorTimeoutIsRemoteCancelIsNot(t *testing.T) {
	timeout := SDKError(fmt.Errorf("get: %w", context.DeadlineExceeded))
	if !IsRemote(timeout) || !errors.Is(timeout, context.DeadlineExceeded) {
		t.Errorf("timeout: remote %v, still a deadline %v", IsRemote(timeout), errors.Is(timeout, context.DeadlineExceeded))
	}
	if canceled := SDKError(context.Canceled); IsRemote(canceled) || !errors.Is(canceled, context.Canceled) {
		t.Errorf("canceled: remote %v", IsRemote(canceled))
	}
}
