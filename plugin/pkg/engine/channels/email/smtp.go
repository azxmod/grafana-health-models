package email

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// TLS modes of the SMTP connection.
const (
	// TLSNone sends in the clear (a local mail catcher)
	TLSNone = "none"
	// TLSStart connects in the clear and upgrades with STARTTLS (port 587; the default)
	TLSStart = "starttls"
	// TLSImplicit connects with TLS from the first byte (port 465)
	TLSImplicit = "tls"
)

// Settings are the app's SMTP settings (jsonData smtpHost, smtpPort, smtpFrom, smtpFromName, smtpUser, smtpTls and the
// secret smtpPassword).
type Settings struct {
	Host     string
	Port     int
	From     string // the sender's address
	FromName string // its display name; "" is "AzX Health Models"
	User     string
	Password string
	TLS      string
	// rootCAs are the certificates the server's is checked against; nil: the system's (the tests set it)
	rootCAs *x509.CertPool
}

// Configured is whether there is somewhere to send from.
func (s Settings) Configured() bool { return s.Host != "" && s.From != "" }

// Addr is host:port; the default port follows the TLS mode.
func (s Settings) Addr() string {
	port := s.Port
	if port == 0 {
		switch s.TLS {
		case TLSImplicit:
			port = 465
		case TLSNone:
			port = 25
		default:
			port = 587
		}
	}
	return net.JoinHostPort(s.Host, strconv.Itoa(port))
}

func (s Settings) tlsConfig() *tls.Config {
	return &tls.Config{ServerName: s.Host, RootCAs: s.rootCAs, MinVersion: tls.VersionTLS12}
}

// connect opens a session to the server, with TLS and sign-in as the settings say.
func (s Settings) connect(ctx context.Context) (*smtp.Client, error) {
	d := net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	var err error
	if s.TLS == TLSImplicit {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: s.tlsConfig()}).DialContext(ctx, "tcp", s.Addr())
	} else {
		conn, err = d.DialContext(ctx, "tcp", s.Addr())
	}
	if err != nil {
		return nil, fmt.Errorf("connecting to %s: %w", s.Addr(), err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(45 * time.Second))
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("the server's greeting: %w", err)
	}
	if s.TLS == "" || s.TLS == TLSStart {
		if err := c.StartTLS(s.tlsConfig()); err != nil {
			_ = c.Close()
			return nil, fmt.Errorf("STARTTLS: %w", err)
		}
	}
	if s.User != "" {
		if err := c.Auth(smtp.PlainAuth("", s.User, s.Password, s.Host)); err != nil {
			_ = c.Close()
			return nil, fmt.Errorf("signing in as %s: %w", s.User, err)
		}
	}
	return c, nil
}

// Check connects, upgrades and signs in as a send would, and quits without sending: the Configuration page's check.
func (s Settings) Check(ctx context.Context) error {
	c, err := s.connect(ctx)
	if err != nil {
		return err
	}
	return c.Quit()
}

// send delivers the raw message to the recipients.
func (s Settings) send(ctx context.Context, to []string, raw []byte) error {
	c, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.Mail(s.From); err != nil {
		return fmt.Errorf("the sender %s: %w", s.From, err)
	}
	for _, r := range to {
		if err := c.Rcpt(r); err != nil {
			return fmt.Errorf("the recipient %s: %w", r, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(raw); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// domain is the sender's domain, for the Message-IDs.
func (s Settings) domain() string {
	if _, d, ok := strings.Cut(s.From, "@"); ok && d != "" {
		return d
	}
	return "azxmod-healthmodels.invalid"
}
