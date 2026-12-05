package email

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// tlsSMTP is a server with a certificate of its own: it takes TLS from the first byte (implicit) or after STARTTLS,
// and AUTH PLAIN only on an encrypted connection, as a real relay does. It keeps what it was given.
type tlsSMTP struct {
	ln       net.Listener
	pool     *x509.CertPool
	cfg      *tls.Config
	implicit bool
	user     string
	pass     string

	mu   sync.Mutex
	auth []string // the credentials of each AUTH PLAIN, "user:password"
	tls  []bool   // whether each message came over TLS
	rcpt []string
}

func newTLSSMTP(t *testing.T, implicit bool) *tlsSMTP {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "fake smtp"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA: true, BasicConstraintsValid: true, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	s := &tlsSMTP{pool: pool, implicit: implicit, user: "u", pass: "secret",
		cfg: &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	s.ln = ln
	if implicit {
		s.ln = tls.NewListener(ln, s.cfg)
	}
	go func() {
		for {
			c, err := s.ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

func (s *tlsSMTP) settings(mode string) Settings {
	_, port, _ := net.SplitHostPort(s.ln.Addr().String())
	p, _ := strconv.Atoi(port)
	return Settings{Host: "127.0.0.1", Port: p, From: "health@example.com", TLS: mode, User: s.user, Password: s.pass, rootCAs: s.pool}
}

func (s *tlsSMTP) serve(c net.Conn) {
	defer c.Close()
	encrypted := s.implicit
	r := bufio.NewReader(c)
	say := func(l string) { _, _ = c.Write([]byte(l + "\r\n")) }
	say("220 fake")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		switch cmd := strings.ToUpper(line); {
		case strings.HasPrefix(cmd, "EHLO"):
			say("250-fake")
			if !encrypted {
				say("250-STARTTLS")
			} else {
				say("250-AUTH PLAIN")
			}
			say("250 8BITMIME")
		case cmd == "STARTTLS" && !encrypted:
			say("220 go ahead")
			tc := tls.Server(c, s.cfg)
			if tc.Handshake() != nil {
				return
			}
			c, r, encrypted = tc, bufio.NewReader(tc), true
			say = func(l string) { _, _ = tc.Write([]byte(l + "\r\n")) }
		case strings.HasPrefix(cmd, "AUTH PLAIN "):
			raw, _ := base64.StdEncoding.DecodeString(line[len("AUTH PLAIN "):])
			parts := strings.Split(string(raw), "\x00")
			if !encrypted || len(parts) != 3 || parts[1] != s.user || parts[2] != s.pass {
				say("535 no")
				continue
			}
			s.mu.Lock()
			s.auth = append(s.auth, parts[1]+":"+parts[2])
			s.mu.Unlock()
			say("235 ok")
		case strings.HasPrefix(cmd, "RCPT TO:"):
			s.mu.Lock()
			s.rcpt = append(s.rcpt, strings.Trim(line[len("RCPT TO:"):], "<> "))
			s.mu.Unlock()
			say("250 ok")
		case cmd == "DATA":
			say("354 go on")
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
			}
			s.mu.Lock()
			s.tls = append(s.tls, encrypted)
			s.mu.Unlock()
			say("250 queued")
		case cmd == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func TestSendOverSTARTTLSAndImplicitTLSWithPlainAuth(t *testing.T) {
	for _, mode := range []string{TLSStart, TLSImplicit, ""} {
		s := newTLSSMTP(t, mode == TLSImplicit)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		c := &Channel{Settings: s.settings(mode)}
		if _, err := c.Post(ctx, "a@x.com", notice()); err != nil {
			t.Errorf("mode %q: %v", mode, err)
		}
		cancel()
		s.mu.Lock()
		if len(s.auth) != 1 || s.auth[0] != "u:secret" || len(s.tls) != 1 || !s.tls[0] || strings.Join(s.rcpt, "|") != "a@x.com" {
			t.Errorf("mode %q: sign-ins %v, over TLS %v, recipients %v", mode, s.auth, s.tls, s.rcpt)
		}
		s.mu.Unlock()
	}
}

func TestCheckSignsInOverTLS(t *testing.T) {
	s := newTLSSMTP(t, false)
	if err := s.settings(TLSStart).Check(context.Background()); err != nil {
		t.Errorf("a good sign-in: %v", err)
	}
	bad := s.settings(TLSStart)
	bad.Password = "wrong"
	if err := bad.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "signing in as u") {
		t.Errorf("a wrong password: %v", err)
	}
}

// A server whose certificate isn't trusted is refused, and so is one that doesn't offer STARTTLS when it is asked for.
func TestTLSIsChecked(t *testing.T) {
	s := newTLSSMTP(t, false)
	untrusted := s.settings(TLSStart)
	untrusted.rootCAs = x509.NewCertPool()
	_, err := (&Channel{Settings: untrusted}).Post(context.Background(), "a@x.com", notice())
	if err == nil || !strings.Contains(card.Explain(err), "STARTTLS") {
		t.Errorf("an untrusted certificate: %v", err)
	}
	plain := newFakeSMTP(t) // no STARTTLS
	set := plain.settings()
	set.TLS = TLSStart
	if _, err := (&Channel{Settings: set}).Post(context.Background(), "a@x.com", notice()); err == nil || !strings.Contains(card.Explain(err), "STARTTLS") {
		t.Errorf("a server without STARTTLS: %v", err)
	}
}
