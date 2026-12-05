package azure

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// The sign-in's gate keeps a token source that doesn't answer (the managed identity endpoint down, or accepting the
// connection and never replying) from holding every read: the identity client retries with growing delays for 20 s or
// more before it gives up, and each read would wait for that on its own.
//
// One attempt per audience is on at a time, with a long bound of its own (attemptTimeout): a slow but healthy identity
// (a cold managed identity, Entra's throttling) still delivers its token, which lands in the SDK's cache for the next
// read. The reads that wait for it wait no longer than waitBound from the attempt's start: later they fail at once
// with "no token within 3 s", while the attempt goes on. An attempt that really fails is remembered, with the reason,
// until a token comes: for a cool-off (10 s, doubling with each attempt that fails, to a minute) the reads fail at once
// with it, then the first read is the next attempt. A rule's reads (ruleReadKey) never take the remembered failure:
// they start or join an attempt and wait for it as long as their own limit.

const (
	waitBound      = 3 * time.Second
	attemptTimeout = 45 * time.Second
	signInCool     = 10 * time.Second
	signInMax      = time.Minute
)

type ruleReadKey struct{}

// withRuleRead marks ctx as an alert rule's read, which the gate never answers from a remembered failure.
func withRuleRead(ctx context.Context) context.Context {
	return context.WithValue(ctx, ruleReadKey{}, true)
}

// TokenFunc gets an access token for the scopes.
type TokenFunc func(ctx context.Context, scopes []string) (string, error)

// SignInError is a token that couldn't be got: Reason says why, in a sentence for people (a kind of failure, never
// the identity client's text: that carries addresses, tenant and client IDs). Its text names Azure sign-in, so the
// pages show what is missing where Azure's data would be.
type SignInError struct{ Reason string }

func (e *SignInError) Error() string { return "Azure sign-in is not available: " + e.Reason }

// NonRetriable tells the SDK's retry policy not to ask again.
func (e *SignInError) NonRetriable() {}

// SignInMarker is in the text of every SignInError.
const SignInMarker = "Azure sign-in is not available"

// signInOf is the SignInError err is or wraps, nil if it isn't one.
func signInOf(err error) *SignInError {
	var s *SignInError
	if errors.As(err, &s) {
		return s
	}
	return nil
}

// IsSignInError says whether err is, or wraps, a SignInError.
func IsSignInError(err error) bool { return signInOf(err) != nil }

// TokenGate gates a token source as described above. One gate serves every scope of a sign-in; each scope has its own
// attempt and failure.
type TokenGate struct {
	// Label names the identity in the reasons ("managed identity")
	Label string

	now     func() time.Time
	wait    time.Duration
	timeout time.Duration
	// onWait is called when a read starts waiting for an attempt (tests)
	onWait func()

	mu     sync.Mutex
	scopes map[string]*gateScope
}

type gateScope struct {
	flight *gateFlight
	fails  int
	until  time.Time
	// err is the last attempt's failure, kept until a token comes
	err error
}

type gateFlight struct {
	done    chan struct{}
	started time.Time
	token   string
	err     error
}

// NewTokenGate is a gate with no failure yet; label names the identity.
func NewTokenGate(label string) *TokenGate {
	return &TokenGate{Label: label, now: time.Now, wait: waitBound, timeout: attemptTimeout, scopes: map[string]*gateScope{}}
}

// Token is next's token, the failure remembered from the last attempt, or "no token yet" for a read that has waited
// as long as the gate lets it. A caller whose context ends stops waiting; the attempt goes on for the others.
func (g *TokenGate) Token(ctx context.Context, scopes []string, next TokenFunc) (string, error) {
	key := strings.Join(scopes, " ")
	rule := ctx.Value(ruleReadKey{}) != nil
	g.mu.Lock()
	s := g.scopes[key]
	if s == nil {
		s = &gateScope{}
		g.scopes[key] = s
	}
	remembered := s.err
	if !rule && remembered != nil && g.now().Before(s.until) {
		g.mu.Unlock()
		return "", remembered
	}
	f := s.flight
	if f == nil {
		f = &gateFlight{done: make(chan struct{}), started: g.now()}
		s.flight = f
		// The attempt isn't the first caller's: its cancellation must not end it for the others, but its values stay
		actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), g.timeout)
		go func() {
			defer cancel()
			token, err := next(actx, scopes)
			g.mu.Lock()
			s.flight = nil
			if err == nil {
				s.fails, s.until, s.err = 0, time.Time{}, nil
			} else {
				err = g.fail(s, err, actx)
			}
			g.mu.Unlock()
			f.token, f.err = token, err
			close(f.done)
		}()
	}
	left := f.started.Add(g.wait).Sub(g.now())
	started := f.started
	g.mu.Unlock()
	if g.onWait != nil {
		g.onWait()
	}
	if rule {
		select {
		case <-f.done:
			return f.token, f.err
		case <-ctx.Done():
			return "", g.ended(ctx, started, remembered)
		}
	}
	if left <= 0 {
		select {
		case <-f.done:
			return f.token, f.err
		default:
			return "", g.noTokenYet(remembered)
		}
	}
	t := time.NewTimer(left)
	defer t.Stop()
	select {
	case <-f.done:
		return f.token, f.err
	case <-t.C:
		return "", g.noTokenYet(remembered)
	case <-ctx.Done():
		return "", g.ended(ctx, started, remembered)
	}
}

// ended is what a read gets whose context ended while it waited. A viewer who left gets the cancellation; a limit
// (its own deadline, or the transport's wait for response headers: the token is fetched inside that call) gets the
// sign-in's error, so it is never taken for an Azure that doesn't answer (the breaker only counts what isn't one).
func (g *TokenGate) ended(ctx context.Context, started time.Time, remembered error) error {
	cause := context.Cause(ctx)
	if errors.Is(cause, context.Canceled) && !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return ctx.Err()
	}
	if remembered != nil {
		return remembered
	}
	return &RemoteError{Err: &SignInError{Reason: fmt.Sprintf("no token within %d s (%s)", max(1, int(g.now().Sub(started).Seconds())), g.Label)}}
}

func (g *TokenGate) noTokenYet(remembered error) error {
	if remembered != nil {
		return remembered
	}
	return &RemoteError{Err: &SignInError{Reason: g.timedOut()}}
}

func (g *TokenGate) timedOut() string {
	return fmt.Sprintf("no token within %d s (%s)", int(g.wait.Seconds()), g.Label)
}

// fail remembers a failed attempt (mu held) and returns the error for the people.
func (g *TokenGate) fail(s *gateScope, err error, actx context.Context) error {
	slog.Debug("Azure sign-in failed", "identity", g.Label, "error", err)
	if signInOf(err) == nil {
		reason := reasonOfSignIn(err, g.Label)
		if errors.Is(actx.Err(), context.DeadlineExceeded) {
			reason = fmt.Sprintf("no token within %d s (%s)", int(g.timeout.Seconds()), g.Label)
		}
		err = &RemoteError{Err: &SignInError{Reason: reason}}
	}
	s.fails = min(s.fails+1, 10)
	s.until = g.now().Add(min(signInCool<<(s.fails-1), signInMax))
	s.err = err
	return err
}

// Problem is the reason the sign-in is failing, "" when it isn't: the last attempt's failure until a token comes, or
// an attempt that has run longer than a read waits.
func (g *TokenGate) Problem() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, s := range g.scopes {
		if se := signInOf(s.err); se != nil {
			return se.Reason
		}
		if s.flight != nil && g.now().Sub(s.flight.started) >= g.wait {
			return g.timedOut()
		}
	}
	return ""
}

var aadstsCode = regexp.MustCompile(`AADSTS\d+`)

// reasonOfSignIn is the kind of failure err is, as a few words: never its text, which carries addresses and IDs.
func reasonOfSignIn(err error, label string) string {
	var dns *net.DNSError
	var op *net.OpError
	var resp interface{ RawResponse() *http.Response }
	switch {
	case errors.As(err, &resp) && resp.RawResponse() != nil:
		r := fmt.Sprintf("the token request was refused: HTTP %d", resp.RawResponse().StatusCode)
		if code := aadstsCode.FindString(err.Error()); code != "" {
			r += ", " + code
		}
		return r + " (" + label + ")"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused (" + label + ")"
	case errors.As(err, &dns):
		return "name not found (" + label + ")"
	case errors.Is(err, context.DeadlineExceeded):
		return "timed out (" + label + ")"
	case errors.As(err, &op) && op.Op == "dial":
		return "no connection (" + label + ")"
	}
	if code := aadstsCode.FindString(err.Error()); code != "" {
		return "the token request failed, " + code + " (" + label + ")"
	}
	return "the token request failed (" + label + ")"
}
