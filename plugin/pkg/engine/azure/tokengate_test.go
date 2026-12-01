package azure

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

var scopesRM = []string{"https://management.azure.com/.default"}

// fetch is a token source that asks an endpoint, as the identity client does.
func fetch(url string) TokenFunc {
	return func(ctx context.Context, _ []string) (string, error) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return "", err
		}
		_ = resp.Body.Close()
		return "tok", nil
	}
}

func newGate() *TokenGate {
	g := NewTokenGate("managed identity")
	g.wait = 50 * time.Millisecond
	return g
}

func TestGateHangingSourceFailsReadsInBoundedTime(t *testing.T) {
	g := newGate()
	g.timeout = 5 * time.Second
	release := make(chan struct{})
	defer close(release)
	hang := func(context.Context, []string) (string, error) { <-release; return "", nil }
	start := time.Now()
	_, err := g.Token(context.Background(), scopesRM, hang)
	if si := signInOf(err); si == nil || si.Reason != "no token within 0 s (managed identity)" || !IsRemote(err) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
	// The attempt is still on: the next read fails at once, and Problem says so
	if _, err := g.Token(context.Background(), scopesRM, hang); signInOf(err) == nil {
		t.Fatalf("second: %v", err)
	}
	if g.Problem() == "" {
		t.Error("no problem reported while the attempt hangs")
	}
}

func TestGateUnreachableEndpointFailsAndNamesTheKind(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close() // nothing listens: connection refused
	g := newGate()
	g.wait = 5 * time.Second
	_, err = g.Token(context.Background(), scopesRM, fetch("http://"+addr+"/msi/token"))
	si := signInOf(err)
	if si == nil || si.Reason != "connection refused (managed identity)" {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("the address is in %q", err)
	}
}

func TestGateHangingHTTPEndpointEndsAtTheAttemptsBound(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	g := newGate()
	g.wait = 5 * time.Second
	g.timeout = 100 * time.Millisecond
	_, err := g.Token(context.Background(), scopesRM, fetch(srv.URL))
	if si := signInOf(err); si == nil || si.Reason != "no token within 0 s (managed identity)" {
		t.Fatalf("err = %v", err)
	}
}

// A token that comes after the reads' bound is kept: no failure is remembered, and the next read asks again.
func TestGateSlowSourceStillDelivers(t *testing.T) {
	g := newGate()
	release := make(chan struct{})
	var calls atomic.Int32
	next := func(context.Context, []string) (string, error) {
		if calls.Add(1) == 1 {
			<-release
		}
		return "tok", nil
	}
	if _, err := g.Token(context.Background(), scopesRM, next); signInOf(err) == nil {
		t.Fatalf("first read: %v", err)
	}
	if g.Problem() == "" {
		t.Error("no problem while the attempt runs past the reads' wait")
	}
	close(release)
	g.wait = time.Minute // a read now waits for the attempt to end
	tok, err := g.Token(context.Background(), scopesRM, next)
	if err != nil || tok != "tok" || g.Problem() != "" || calls.Load() != 1 {
		t.Fatalf("joined: %q %v, problem %q, %d calls", tok, err, g.Problem(), calls.Load())
	}
	if tok, err := g.Token(context.Background(), scopesRM, next); err != nil || tok != "tok" || calls.Load() != 2 {
		t.Fatalf("next read: %q %v, %d calls", tok, err, calls.Load())
	}
}

func TestGateParallelReadsMakeOneAttempt(t *testing.T) {
	g := newGate()
	g.wait = time.Minute
	var calls atomic.Int32
	enter, leave := make(chan struct{}), make(chan struct{})
	next := func(context.Context, []string) (string, error) {
		calls.Add(1)
		close(enter)
		<-leave
		return "", errors.New("connection refused")
	}
	const n = 50
	var wg sync.WaitGroup
	errs := make([]error, n)
	wg.Add(1)
	go func() { defer wg.Done(); _, errs[0] = g.Token(context.Background(), scopesRM, next) }()
	<-enter
	for i := 1; i < n; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, errs[i] = g.Token(context.Background(), scopesRM, next) }()
	}
	close(leave)
	wg.Wait()
	for i, e := range errs {
		if signInOf(e) == nil {
			t.Fatalf("read %d: %v", i, e)
		}
	}
	if _, err := g.Token(context.Background(), scopesRM, next); signInOf(err) == nil {
		t.Fatalf("after: %v", err)
	}
	if c := calls.Load(); c != 1 {
		t.Errorf("%d attempts, want 1", c)
	}
}

// The caller that started the attempt leaves: the attempt goes on, once, and the other gets its token.
func TestGateFirstCallerCancelled(t *testing.T) {
	g := newGate()
	g.wait = time.Minute
	waiting := make(chan struct{}, 2)
	g.onWait = func() { waiting <- struct{}{} }
	var calls atomic.Int32
	leave := make(chan struct{})
	next := func(ctx context.Context, _ []string) (string, error) {
		calls.Add(1)
		<-leave
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "tok", nil
	}
	first, cancel := context.WithCancel(context.Background())
	firstErr := make(chan error, 1)
	go func() { _, err := g.Token(first, scopesRM, next); firstErr <- err }()
	<-waiting
	got := make(chan string, 1)
	go func() { tok, _ := g.Token(context.Background(), scopesRM, next); got <- tok }()
	<-waiting // both are in
	cancel()
	if err := <-firstErr; !errors.Is(err, context.Canceled) {
		t.Fatalf("first: %v", err)
	}
	close(leave)
	if tok := <-got; tok != "tok" || calls.Load() != 1 {
		t.Errorf("the other read got %q after %d attempts", tok, calls.Load())
	}
}

// A rule's read that waits on a hung sign-in until the transport's wait for headers ends gets the sign-in error, and
// the breaker is not told Azure didn't answer.
func TestRuleReadWaitingOnHungSignInLeavesTheBreaker(t *testing.T) {
	old := headerTimeout
	headerTimeout = 30 * time.Millisecond
	defer func() { headerTimeout = old }()
	g := newGate()
	release := make(chan struct{})
	defer close(release)
	hang := func(context.Context, []string) (string, error) { <-release; return "", nil }
	o := newObserver()
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		_, err := g.Token(req.Context(), scopesRM, hang)
		return nil, fmt.Errorf("failed to retrieve Azure access token: %w", err)
	})
	hc := counted(&http.Client{Transport: rt}, o)
	for i := 0; i < 2*breakerFails; i++ {
		req, _ := http.NewRequestWithContext(WithClass(context.Background(), ClassRule), http.MethodGet, "https://management.azure.com/x", nil)
		_, err := hc.Do(req)
		if signInOf(err) == nil {
			t.Fatalf("read %d: %v", i, err)
		}
	}
	if o.br.open(o.now()) || o.br.fails != 0 {
		t.Errorf("the breaker was told: open %v, fails %d", o.br.open(o.now()), o.br.fails)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// While a rule's attempt runs in the cool-off, a page's read gets the remembered reason, not "no token yet".
func TestGatePageReadGetsTheRememberedReason(t *testing.T) {
	g := newGate()
	g.wait = time.Minute
	_, _ = g.Token(context.Background(), scopesRM, func(context.Context, []string) (string, error) {
		return "", syscall.ECONNREFUSED
	})
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{})
	go func() {
		_, _ = g.Token(withRuleRead(context.Background()), scopesRM, func(context.Context, []string) (string, error) {
			close(started)
			<-release
			return "", nil
		})
	}()
	<-started
	_, err := g.Token(context.Background(), scopesRM, nil)
	if si := signInOf(err); si == nil || si.Reason != "connection refused (managed identity)" {
		t.Fatalf("err = %v", err)
	}
}

func TestGateRuleReadIgnoresTheRememberedFailure(t *testing.T) {
	g := newGate()
	now := time.Now()
	g.now = func() time.Time { return now }
	g.wait = time.Minute
	up := false
	next := func(context.Context, []string) (string, error) {
		if !up {
			return "", errors.New("down")
		}
		return "tok", nil
	}
	if _, err := g.Token(context.Background(), scopesRM, next); err == nil {
		t.Fatal("no failure")
	}
	up = true
	if _, err := g.Token(context.Background(), scopesRM, next); err == nil {
		t.Fatal("a page's read got a token within the cool-off")
	}
	tok, err := g.Token(withRuleRead(context.Background()), scopesRM, next)
	if err != nil || tok != "tok" || g.Problem() != "" {
		t.Fatalf("rule read: %q %v %q", tok, err, g.Problem())
	}
}

func TestGateRecoversAfterCoolOffAndKeepsProblemMeanwhile(t *testing.T) {
	g := newGate()
	now := time.Now()
	g.now = func() time.Time { return now }
	g.wait = time.Minute
	up := false
	calls := 0
	next := func(context.Context, []string) (string, error) {
		calls++
		if !up {
			return "", errors.New("down")
		}
		return "tok", nil
	}
	_, _ = g.Token(context.Background(), scopesRM, next)
	up = true
	if _, err := g.Token(context.Background(), scopesRM, next); err == nil || calls != 1 {
		t.Fatalf("within the cool-off: %v, %d attempts", err, calls)
	}
	now = now.Add(signInCool + time.Second)
	if g.Problem() == "" {
		t.Error("the problem went with the cool-off, before a token came")
	}
	tok, err := g.Token(context.Background(), scopesRM, next)
	if err != nil || tok != "tok" || g.Problem() != "" {
		t.Fatalf("after: %q %v %q", tok, err, g.Problem())
	}
}

func TestGateCoolOffDoubles(t *testing.T) {
	g := newGate()
	now := time.Now()
	g.now = func() time.Time { return now }
	g.wait = time.Minute
	calls := 0
	next := func(context.Context, []string) (string, error) { calls++; return "", errors.New("down") }
	_, _ = g.Token(context.Background(), scopesRM, next)
	now = now.Add(signInCool + time.Second)
	_, _ = g.Token(context.Background(), scopesRM, next)
	now = now.Add(signInCool + time.Second) // inside the second cool-off (20 s)
	_, _ = g.Token(context.Background(), scopesRM, next)
	if calls != 2 {
		t.Errorf("%d attempts, want 2", calls)
	}
}

type respErr struct {
	msg  string
	resp *http.Response
}

func (e respErr) Error() string               { return e.msg }
func (e respErr) RawResponse() *http.Response { return e.resp }

// The reason is the kind of failure: no address, tenant or client ID, no link.
func TestReasonNamesTheKindNeverTheText(t *testing.T) {
	const guid = "0b5a2d2e-6c7f-4e53-9a1b-3f1d2c4e5a6b"
	text := "ClientSecretCredential authentication failed: POST https://login.microsoftonline.com/" + guid + "/oauth2/v2.0/token\n" +
		"RESPONSE 401: 401 Unauthorized\nAADSTS7000215: Invalid client secret provided. client " + guid +
		"\nTo troubleshoot, visit https://aka.ms/azsdk/go/identity/troubleshoot#client-secret"
	cases := map[string]struct {
		err  error
		want string
	}{
		"401":     {respErr{text, &http.Response{StatusCode: 401}}, "the token request was refused: HTTP 401, AADSTS7000215 (app registration)"},
		"refused": {fmt.Errorf("dial tcp 127.0.0.1:9778: %w", &net.OpError{Op: "dial", Err: fmt.Errorf("x: %w", syscall.ECONNREFUSED)}), "connection refused (app registration)"},
		"other":   {errors.New(text), "the token request failed, AADSTS7000215 (app registration)"},
	}
	for name, c := range cases {
		got := reasonOfSignIn(c.err, "app registration")
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		for _, bad := range []string{guid, "https://", "login.microsoftonline", "troubleshoot", "127.0.0.1"} {
			if strings.Contains(got, bad) {
				t.Errorf("%s: %q has %q", name, got, bad)
			}
		}
	}
}
