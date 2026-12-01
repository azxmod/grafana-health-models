package azure

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Class says who a request is for: a viewer's page (the default), the background reads of the poll and the recorder,
// or an alert rule. The breaker spares the rule's reads (breaker.go), and the background reads wait for one of
// backgroundConcurrency places, so a round over every model never takes the connections a page needs.
type Class string

const (
	ClassPage       Class = "page"
	ClassBackground Class = "background"
	ClassRule       Class = "rule"
)

// backgroundConcurrency is how many background requests are in flight at once.
const backgroundConcurrency = 4

// slowRead is how long a request takes before it is logged and counted as slow.
const slowRead = time.Second

type classKey struct{}
type attemptKey struct{}

// WithClass is ctx marked as the class's.
func WithClass(ctx context.Context, c Class) context.Context {
	return context.WithValue(ctx, classKey{}, c)
}

func withAttempt(ctx context.Context, n int) context.Context {
	return context.WithValue(ctx, attemptKey{}, n)
}

// SetClassifier says which contexts are an alert rule's or the background's (the health models' package knows; this one
// imports nothing of ours). A context with no class of either is a page's.
func (c *Client) SetClassifier(rule, background func(context.Context) bool) {
	if c.obs != nil {
		c.obs.isRule, c.obs.isBackground = rule, background
	}
}

// Unreachable says whether the breaker is open: requests of pages and of the background fail at once.
func (c *Client) Unreachable() bool {
	return c != nil && c.obs != nil && c.obs.br.open(c.obs.now())
}

// ReadStat is what the last hour's requests of one kind came to.
type ReadStat struct {
	Kind string
	// Requests are all of them; Slow took a second or more; Failed gave no answer (a failure, a throttle, the caller's
	// limit); Over answered after overRead. A request is a Failed or an Over, never both: those are what Diagnostics counts.
	Requests, Slow, Failed, Over int
	Slowest                      time.Duration
}

// ReadStats are the last hour's requests by kind (the operation, never a resource's name), most troubled first.
func (c *Client) ReadStats() []ReadStat {
	if c == nil || c.obs == nil {
		return nil
	}
	return c.obs.stats()
}

// observer watches the requests of one client: the breaker, the background places, and a count per minute and kind.
type observer struct {
	now                  func() time.Time
	isRule, isBackground func(context.Context) bool
	br                   breaker
	bg                   chan struct{}

	mu      sync.Mutex
	minutes map[int64]map[string]*ReadStat
	logged  map[string]logNote
}

type logNote struct {
	at         time.Time
	suppressed int
}

func newObserver() *observer {
	return &observer{now: time.Now, bg: make(chan struct{}, backgroundConcurrency),
		minutes: map[int64]map[string]*ReadStat{}, logged: map[string]logNote{}}
}

func (o *observer) classOf(ctx context.Context) Class {
	if c, ok := ctx.Value(classKey{}).(Class); ok {
		return c
	}
	if o.isRule != nil && o.isRule(ctx) {
		return ClassRule
	}
	if o.isBackground != nil && o.isBackground(ctx) {
		return ClassBackground
	}
	return ClassPage
}

// kindOf names what a request reads without naming a resource: Resource Manager paths keep the resource types and
// the actions after "providers/<namespace>" and drop the names between them.
func kindOf(req *http.Request) string {
	p := strings.Trim(req.URL.Path, "/")
	if strings.Contains(req.URL.Host, "loganalytics") || strings.Contains(req.URL.Host, "applicationinsights") {
		return "Log Analytics query"
	}
	segs := strings.Split(p, "/")
	for i, s := range segs {
		if strings.EqualFold(s, "providers") && i+1 < len(segs) {
			ns := segs[i+1]
			kept := []string{ns}
			for j := i + 2; j < len(segs); j += 2 {
				kept = append(kept, segs[j])
			}
			return strings.Join(kept, "/")
		}
	}
	if len(segs) > 0 && segs[0] != "" {
		return segs[0]
	}
	return "other"
}

// reasonOf is the class of a transport failure; the error's text can carry the address, so it isn't logged.
func reasonOf(err error) string {
	var dns *net.DNSError
	var op *net.OpError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.As(err, &dns):
		return "dns"
	case errors.As(err, &op) && op.Op == "dial":
		return "connection"
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "timeout"
	}
	if strings.Contains(err.Error(), "tls") || strings.Contains(err.Error(), "x509") {
		return "tls"
	}
	return "transport"
}

// acquire waits for a background place (and gives it back with the returned func); other classes need none.
func (o *observer) acquire(ctx context.Context, class Class) (func(), error) {
	if class != ClassBackground {
		return func() {}, nil
	}
	select {
	case o.bg <- struct{}{}:
		return func() { <-o.bg }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// headerTimeout is how long Azure may take to start its answer before it counts as not answering.
var headerTimeout = 30 * time.Second

// overRead is how long a read may take before it counts as over the limit a page waits for (core.LiveReadTimeout).
const overRead = 10 * time.Second

// slowWarn is how long a request takes before its log line is a warning (a second or more is logged at debug level).
const slowWarn = 5 * time.Second

var errNoHeaders = errors.New("no response headers")

// authFailure says whether err is the sign-in's (the token for Azure couldn't be got), which says nothing of Azure.
func authFailure(err error) bool {
	m := err.Error()
	return strings.Contains(m, "failed to retrieve Azure access token") || strings.Contains(m, "failed to obtain user session") ||
		strings.Contains(m, "invalid Azure configuration")
}

// done records a finished request: its time, how it ended, the breaker, and a log line when it failed or took long.
// Only a request that couldn't reach Azure counts for the breaker: no connection, DNS, TLS, a reset, no response
// headers in headerTimeout, a 502, 503 or 504. The caller's deadline or leaving, a failure to sign in, and a failure
// while reading a body Azure had begun to answer never do.
func (o *observer) done(req *http.Request, rctx context.Context, kind string, class Class, gen int, start time.Time, resp *http.Response, err error) {
	took := o.now().Sub(start)
	reason, status := "", 0
	failed, unreached := false, false
	callerErr := req.Context().Err()
	switch {
	case err != nil && signInOf(err) != nil:
		return // the sign-in's failure is one line of its own (Diagnostics), not a count of failed reads
	case err != nil && errors.Is(callerErr, context.Canceled):
		return // a viewer left: nothing about Azure
	case err != nil && callerErr != nil:
		failed, reason = true, "timeout" // the caller's own limit
	case err != nil && errors.Is(context.Cause(rctx), errNoHeaders):
		failed, unreached, reason = true, true, "timeout"
	case err != nil && resp != nil:
		failed, reason = true, "body" // the answer had begun
	case err != nil && authFailure(err):
		failed, reason = true, "auth"
	case err != nil:
		failed, unreached, reason = true, true, reasonOf(err)
	case resp.StatusCode == http.StatusBadGateway || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout:
		status, failed, unreached, reason = resp.StatusCode, true, true, "http"
	case resp.StatusCode == http.StatusTooManyRequests:
		status, failed, reason = resp.StatusCode, true, "throttled"
	case resp.StatusCode >= 500:
		status, failed, reason = resp.StatusCode, true, "http"
	default:
		status = resp.StatusCode
	}
	switch {
	case unreached:
		o.br.failed(gen, o.now())
	case reason != "auth" && (resp != nil || !failed):
		o.br.answered()
	}
	slow, over := took >= slowRead, !failed && took >= overRead
	o.count(kind, slow, failed, over, took)
	if !slow && !failed {
		return
	}
	attempt, _ := req.Context().Value(attemptKey{}).(int)
	attrs := []any{"kind", kind, "class", string(class), "ms", took.Milliseconds(), "status", status, "reason", reason, "attempt", attempt + 1}
	if !failed && took < slowWarn {
		slog.Debug("An Azure read was slow", attrs...)
		return
	}
	key := kind + "|" + reason
	o.mu.Lock()
	n := o.logged[key]
	if n.at != (time.Time{}) && o.now().Sub(n.at) < 5*time.Second {
		n.suppressed++
		o.logged[key] = n
		o.mu.Unlock()
		return
	}
	o.logged[key] = logNote{at: o.now()}
	o.mu.Unlock()
	slog.Warn("An Azure read was slow or failed", append(attrs, "alsoSuppressed", n.suppressed)...)
}

func (o *observer) count(kind string, slow, failed, over bool, took time.Duration) {
	o.mu.Lock()
	defer o.mu.Unlock()
	minute := o.now().Unix() / 60
	m := o.minutes[minute]
	if m == nil {
		for k := range o.minutes {
			if k < minute-60 {
				delete(o.minutes, k)
			}
		}
		m = map[string]*ReadStat{}
		o.minutes[minute] = m
	}
	s := m[kind]
	if s == nil {
		s = &ReadStat{Kind: kind}
		m[kind] = s
	}
	s.Requests++
	if slow {
		s.Slow++
	}
	if failed {
		s.Failed++
	}
	if over {
		s.Over++
	}
	s.Slowest = max(s.Slowest, took)
}

func (o *observer) stats() []ReadStat {
	o.mu.Lock()
	defer o.mu.Unlock()
	from := o.now().Unix()/60 - 59
	sum := map[string]*ReadStat{}
	for minute, m := range o.minutes {
		if minute < from {
			continue
		}
		for k, s := range m {
			t := sum[k]
			if t == nil {
				t = &ReadStat{Kind: k}
				sum[k] = t
			}
			t.Requests += s.Requests
			t.Slow += s.Slow
			t.Failed += s.Failed
			t.Over += s.Over
			t.Slowest = max(t.Slowest, s.Slowest)
		}
	}
	out := make([]ReadStat, 0, len(sum))
	for _, s := range sum {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Failed+out[i].Over, out[j].Failed+out[j].Over
		if a != b {
			return a > b
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}
