package azure

import "errors"

// RemoteError marks an error as Azure's, not this program's: an error answer (Error), a throttle, a timeout, a
// network failure, no Log Analytics sign-in. Its text is the wrapped error's. The plugin's datasource answers it as
// a downstream error, so Grafana doesn't count it against the plugin.
type RemoteError struct{ Err error }

func (e *RemoteError) Error() string { return e.Err.Error() }
func (e *RemoteError) Unwrap() error { return e.Err }

// remote marks err as Azure's; nil stays nil.
func remote(err error) error {
	if err == nil {
		return nil
	}
	return &RemoteError{Err: err}
}

// IsRemote is whether err, or an error it wraps, is Azure's (RemoteError or an ARM error answer).
func IsRemote(err error) bool {
	var r *RemoteError
	var arm *Error
	return errors.As(err, &r) || errors.As(err, &arm)
}

// Remote is err marked as Azure's (RemoteError): for a failure of a read that depends on Azure, made outside this package.
func Remote(err error) error { return remote(err) }
