package email

import (
	"bufio"
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// fakeSMTP is a server that takes one message per connection without TLS or sign-in, and keeps what it was told.
type fakeSMTP struct {
	ln   net.Listener
	mu   sync.Mutex
	from string
	rcpt []string
	data string
}

func newFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(c)
		}
	}()
	return f
}

func (f *fakeSMTP) settings() Settings {
	host, port, _ := net.SplitHostPort(f.ln.Addr().String())
	p, _ := strconv.Atoi(port)
	return Settings{Host: host, Port: p, From: "health@example.com", TLS: TLSNone}
}

func (f *fakeSMTP) serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	say := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
	say("220 fake ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimSpace(line)
		switch cmd := strings.ToUpper(line); {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			say("250 fake")
		case strings.HasPrefix(cmd, "MAIL FROM:"):
			f.mu.Lock()
			f.from = strings.Trim(line[len("MAIL FROM:"):], "<> ")
			f.mu.Unlock()
			say("250 ok")
		case strings.HasPrefix(cmd, "RCPT TO:"):
			addr := strings.Trim(line[len("RCPT TO:"):], "<> ")
			if strings.HasPrefix(addr, "bad@") {
				say("550 no such user")
				continue
			}
			f.mu.Lock()
			f.rcpt = append(f.rcpt, addr)
			f.mu.Unlock()
			say("250 ok")
		case cmd == "DATA":
			say("354 go on")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			f.mu.Lock()
			f.data = b.String()
			f.mu.Unlock()
			say("250 queued")
		case cmd == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func TestSendOverSMTP(t *testing.T) {
	f := newFakeSMTP(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c := &Channel{Settings: f.settings()}
	if _, err := c.Post(ctx, "a@x.com,b@x.com", notice()); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.from != "health@example.com" || strings.Join(f.rcpt, "|") != "a@x.com|b@x.com" || !strings.Contains(f.data, "Message-ID: <hm.") {
		t.Errorf("from %q, to %v, data %d bytes", f.from, f.rcpt, len(f.data))
	}
}

func TestARefusedRecipientIsAFailureWithItsReason(t *testing.T) {
	f := newFakeSMTP(t)
	c := &Channel{Settings: f.settings()}
	_, err := c.Post(context.Background(), "bad@x.com", notice())
	if err == nil || !strings.Contains(card.Explain(err), "bad@x.com") || !strings.Contains(card.Explain(err), "550") {
		t.Errorf("%v", err)
	}
}

func TestCheckConnects(t *testing.T) {
	f := newFakeSMTP(t)
	if err := f.settings().Check(context.Background()); err != nil {
		t.Errorf("check against a server that answers: %v", err)
	}
	s := f.settings()
	_ = f.ln.Close()
	if err := s.Check(context.Background()); err == nil {
		t.Error("check against a closed port passed")
	}
}

func TestAddrAndDefaults(t *testing.T) {
	for s, want := range map[Settings]string{
		{Host: "h"}:                   "h:587",
		{Host: "h", TLS: TLSImplicit}: "h:465",
		{Host: "h", TLS: TLSNone}:     "h:25",
		{Host: "h", Port: 1025}:       "h:1025",
	} {
		if got := s.Addr(); got != want {
			t.Errorf("%+v: %q, want %q", s, got, want)
		}
	}
	if (Settings{Host: "h"}).Configured() || !(Settings{Host: "h", From: "a@b"}).Configured() {
		t.Error("Configured wants a host and a sender")
	}
	if d := (Settings{From: "a@mail.example.org"}).domain(); d != "mail.example.org" {
		t.Errorf("domain %q", d)
	}
}
