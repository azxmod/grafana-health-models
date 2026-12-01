// Command msimock is a managed identity endpoint for local development, backed by the developer's `az login`.
//
//	go run ./tools/msimock [-port 9777] [-addr 127.0.0.1] [-secret-file .secrets/msimock-9777.secret]
//
// Azure's managed identity (App Service, Container Apps) is an HTTP endpoint inside the host: the process reads
// IDENTITY_ENDPOINT and IDENTITY_HEADER from its environment and sends
//
//	GET $IDENTITY_ENDPOINT?api-version=2019-08-01&resource=<audience>[&client_id=…]
//	X-IDENTITY-HEADER: $IDENTITY_HEADER
//
// and gets {"access_token", "expires_on" (epoch seconds, as a string), "resource", "token_type": "Bearer"}
// (https://learn.microsoft.com/azure/app-service/overview-managed-identity#rest-endpoint-reference; azidentity's
// ManagedIdentityCredential uses exactly this when both variables are set). This program answers it with
// `az account get-access-token --resource <audience>`, so a local Grafana signs in through the same managed
// identity code path as in Azure. client_id is ignored: the token is the az login's, which may be a production tenant.
//
// Security: the audience must be on an allow-list. The default is what our datasource and Grafana's Azure Monitor
// datasource need: Azure Resource Manager (https://management.azure.com: health models, metrics, Resource Graph) and
// Log Analytics (https://api.loganalytics.io: KQL), both in the public cloud, each also as ".../" and ".../.default".
// -allow adds more (comma list, repeatable), for example the Azure Monitor workspace's Prometheus audience
// https://prometheus.monitor.azure.com, which is the next one until PromQL charts need it by default; no sovereign
// clouds.
// anything else is refused with 403, so a process that gets hold of the secret can't ask for Graph, Key Vault or
// Storage tokens. It listens on a loopback address only. That keeps the network out, but on Docker Desktop (macOS)
// every container reaches the host's loopback as host.docker.internal, so what stops the other containers is the
// secret: a request needs it in X-IDENTITY-HEADER (a random value, written 0600 to -secret-file the first time and
// kept across restarts, never printed). A request with an Origin header (a browser) or a Host other than loopback or
// host.docker.internal is refused. az's error text (it can carry tenant IDs and sign-in names) goes to the log, not
// to the caller. Tokens are cached in memory per resource until five minutes before they expire. Development only:
// it is not in the examples or the image.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	apiVersion   = "2019-08-01"
	headerName   = "X-IDENTITY-HEADER"
	refreshAhead = 5 * time.Minute
	azTimeout    = 60 * time.Second
)

var defaultAllowed = []string{"https://management.azure.com", "https://api.loganalytics.io"}

// audience is resource without a trailing "/.default" or "/": the form the allow-list compares.
func audience(resource string) string {
	return strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(resource, "/.default"), "/"), "/")
}

// listFlag is a comma list that can also be given more than once.
type listFlag []string

func (l *listFlag) String() string { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error {
	for _, a := range strings.Split(v, ",") {
		if a = strings.TrimSpace(a); a != "" {
			*l = append(*l, audience(a))
		}
	}
	return nil
}

// resourceRE accepts an https URL, an api:// URI or an application ID: what az takes after --resource, and nothing
// that could read as an option.
var resourceRE = regexp.MustCompile(`^(https://[A-Za-z0-9._~:/%-]+|api://[A-Za-z0-9._~:/%-]+|[0-9a-fA-F-]{36})$`)

// azRunner runs `az` with the arguments and returns its stdout; stderr is part of the error.
type azRunner func(ctx context.Context, args ...string) ([]byte, error)

func runAz(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, azTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "az", args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(msg)
	}
	return out, nil
}

type cached struct {
	token   string
	expires time.Time
}

// server answers managed identity token requests.
type server struct {
	secret  string
	az      azRunner
	now     func() time.Time
	allowed map[string]bool
	logf    func(format string, args ...any)

	mu    sync.Mutex
	cache map[string]cached
}

func newServer(secret string, az azRunner, extraAllowed ...string) *server {
	s := &server{secret: secret, az: az, now: time.Now, logf: log.Printf, cache: map[string]cached{}, allowed: map[string]bool{}}
	for _, a := range append(append([]string{}, defaultAllowed...), extraAllowed...) {
		s.allowed[audience(a)] = true
	}
	return s
}

// hostAllowed reports whether the Host header names this machine's loopback or Docker's name for the host.
func hostAllowed(host string) bool {
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	if h == "localhost" || h == "host.docker.internal" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresOn   string `json:"expires_on"`
	Resource    string `json:"resource"`
	TokenType   string `json:"token_type"`
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"statusCode": status, "message": msg})
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != "" || !hostAllowed(r.Host) {
		writeError(w, http.StatusForbidden, "refused: a browser request, or a Host other than loopback or host.docker.internal")
		return
	}
	if subtle.ConstantTimeCompare([]byte(r.Header.Get(headerName)), []byte(s.secret)) != 1 {
		writeError(w, http.StatusForbidden, "missing or wrong "+headerName)
		return
	}
	if r.Method != http.MethodGet || r.URL.Path != "/msi/token" {
		writeError(w, http.StatusNotFound, "only GET /msi/token is served")
		return
	}
	q := r.URL.Query()
	if v := q.Get("api-version"); v != apiVersion {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("api-version %q is not supported, use %s", v, apiVersion))
		return
	}
	resource := q.Get("resource")
	if !resourceRE.MatchString(resource) {
		writeError(w, http.StatusBadRequest, "resource is missing or not an https URL or application ID")
		return
	}
	if !s.allowed[audience(resource)] {
		writeError(w, http.StatusForbidden, fmt.Sprintf("audience %q is not allowed; msimock hands out tokens for %s only (start it with -allow to add more)", resource, strings.Join(s.allowedList(), ", ")))
		return
	}
	token, expires, err := s.token(r.Context(), resource)
	if err != nil {
		s.logf("az account get-access-token for %s failed: %v", resource, err)
		writeError(w, http.StatusBadGateway, fmt.Sprintf("az could not get a token for %s; see the msimock log", resource))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(tokenResponse{
		AccessToken: token,
		ExpiresOn:   strconv.FormatInt(expires.Unix(), 10),
		Resource:    resource,
		TokenType:   "Bearer",
	})
}

func (s *server) allowedList() []string {
	var l []string
	for a := range s.allowed {
		l = append(l, a)
	}
	sort.Strings(l)
	return l
}

// token returns the cached token for resource, or asks az (which hands out its own cached token until about five
// minutes before it expires, so the refresh margin is the same).
func (s *server) token(ctx context.Context, resource string) (string, time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.cache[resource]; ok && s.now().Before(c.expires.Add(-refreshAhead)) {
		return c.token, c.expires, nil
	}
	arg := "--resource=" + resource
	if strings.HasSuffix(resource, "/.default") {
		arg = "--scope=" + resource
	}
	out, err := s.az(ctx, "account", "get-access-token", arg, "-o", "json")
	if err != nil {
		return "", time.Time{}, err
	}
	token, expires, err := parseAz(out)
	if err != nil {
		return "", time.Time{}, err
	}
	s.cache[resource] = cached{token, expires}
	return token, expires, nil
}

// parseAz reads the JSON of `az account get-access-token`: expires_on is epoch seconds (az 2.54+); older versions
// only have expiresOn, a local time "2006-01-02 15:04:05.000000".
func parseAz(raw []byte) (string, time.Time, error) {
	var f struct {
		AccessToken string `json:"accessToken"`
		ExpiresOn   any    `json:"expires_on"`
		ExpiresOnS  string `json:"expiresOn"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return "", time.Time{}, fmt.Errorf("unexpected az output: %w", err)
	}
	if f.AccessToken == "" {
		return "", time.Time{}, errors.New("az returned no accessToken")
	}
	switch v := f.ExpiresOn.(type) {
	case float64:
		return f.AccessToken, time.Unix(int64(v), 0), nil
	case string:
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return f.AccessToken, time.Unix(n, 0), nil
		}
	}
	for _, layout := range []string{"2006-01-02 15:04:05.000000", "2006-01-02 15:04:05"} {
		if t, err := time.ParseInLocation(layout, f.ExpiresOnS, time.Local); err == nil {
			return f.AccessToken, t, nil
		}
	}
	return "", time.Time{}, errors.New("az returned no expiry")
}

// loadSecret returns the secret in path, or makes a new one (32 random bytes as hex) and writes it there with mode
// 0600. A secret that is already there is kept, so a restart of this program doesn't break a Grafana that read it
// when it started.
func loadSecret(path string) (string, error) {
	if b, err := os.ReadFile(path); err == nil {
		if s := strings.TrimSpace(string(b)); len(s) >= 32 {
			// Whatever the mode was, only the owner reads it from now on
			return s, os.Chmod(path, 0o600)
		}
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	secret := hex.EncodeToString(b)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(secret+"\n"), 0o600); err != nil {
		return "", err
	}
	return secret, os.Rename(tmp, path)
}

func main() {
	port := flag.Int("port", 9777, "port to listen on")
	addr := flag.String("addr", "127.0.0.1", "address to listen on; only a loopback address is accepted")
	secretFile := flag.String("secret-file", "", "file for the secret (the value of IDENTITY_HEADER), mode 0600; default .secrets/msimock-<port>.secret")
	var allow listFlag
	flag.Var(&allow, "allow", "audience to hand out tokens for besides the defaults, Azure Resource Manager (https://management.azure.com) and Log Analytics (https://api.loganalytics.io) in the public cloud (comma list, repeatable), e.g. https://prometheus.monitor.azure.com")
	flag.Parse()
	if *secretFile == "" {
		*secretFile = filepath.Join(".secrets", fmt.Sprintf("msimock-%d.secret", *port))
	}
	if ip := net.ParseIP(*addr); ip == nil || !ip.IsLoopback() {
		log.Fatalf("-addr %q: only a loopback address is allowed", *addr)
	}
	secret, err := loadSecret(*secretFile)
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(*addr, strconv.Itoa(*port)))
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("msimock listening on %s, secret in %s", ln.Addr(), *secretFile)
	log.Fatal((&http.Server{Handler: newServer(secret, runAz, allow...), ReadHeaderTimeout: 10 * time.Second}).Serve(ln))
}
