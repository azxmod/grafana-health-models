package azure

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// Every request the datasource's Azure clients send is counted and logged at debug level (method, host and path,
// never the query: it can carry a KQL text), and the count of the last hour is logged at info: how often the sources
// call Azure is what the poll keeps independent of the number of viewers. The Resource Manager client's requests are
// also watched (observe.go: slow or failed ones logged and counted by kind, the background places) and go through the
// breaker (breaker.go).

var requests struct {
	sync.Mutex
	n      int
	logged time.Time
}

// countingTransport counts the requests it sends; with an observer it also watches them.
type countingTransport struct {
	next http.RoundTripper
	obs  *observer
}

func (t countingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	slog.Debug("Azure request", "method", req.Method, "host", req.URL.Host, "path", req.URL.Path)
	requests.Lock()
	if requests.logged.IsZero() {
		requests.logged = time.Now()
	}
	requests.n++
	if time.Since(requests.logged) >= time.Hour {
		slog.Info("Requests to Azure in the last hour", "requests", requests.n)
		requests.n, requests.logged = 0, time.Now()
	}
	requests.Unlock()
	o := t.obs
	if o == nil {
		return t.next.RoundTrip(req)
	}
	class := o.classOf(req.Context())
	gen, ok := o.br.admit(class, o.now())
	if !ok {
		return nil, ErrUnreachable
	}
	release, err := o.acquire(req.Context(), class)
	if err != nil {
		return nil, err
	}
	kind, start := kindOf(req), o.now()
	if class == ClassRule {
		req = req.WithContext(withRuleRead(req.Context())) // the sign-in's gate lets a rule's read ask for a token
	}
	// No response headers within headerTimeout is an Azure that doesn't answer, whatever the caller's own limit is: the
	// caller's deadline says nothing about Azure (the breaker never counts it), this does.
	rctx, cancel := context.WithCancelCause(req.Context())
	timer := time.AfterFunc(headerTimeout, func() { cancel(errNoHeaders) })
	resp, err := t.next.RoundTrip(req.WithContext(rctx))
	timer.Stop()
	if err != nil {
		cancel(nil)
		release()
		o.done(req, rctx, kind, class, gen, start, nil, err)
		// The sign-in's failure is shown as it is, not behind the HTTP client's "failed to retrieve" prefix
		if si := signInOf(err); si != nil {
			return nil, &RemoteError{Err: si}
		}
		return nil, err
	}
	// The read of the body is part of the request's time (a Resource Graph answer is made while it is read)
	resp.Body = &timedBody{ReadCloser: resp.Body, finish: func(err error) {
		cancel(nil)
		release()
		o.done(req, rctx, kind, class, gen, start, resp, err)
	}}
	return resp, nil
}

// timedBody calls finish once, when the body is read to its end, fails or is closed.
type timedBody struct {
	io.ReadCloser
	once   sync.Once
	finish func(err error)
}

func (b *timedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && err != io.EOF {
		b.once.Do(func() { b.finish(err) })
	} else if err == io.EOF {
		b.once.Do(func() { b.finish(nil) })
	}
	return n, err
}

func (b *timedBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(func() { b.finish(nil) })
	return err
}

// counted is c with its transport counting the requests, and watching them when obs is set.
func counted(c *http.Client, obs *observer) *http.Client {
	next := c.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	c.Transport = countingTransport{next, obs}
	return c
}
