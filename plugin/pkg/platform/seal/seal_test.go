package seal

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func newKey(t *testing.T) Key {
	t.Helper()
	b := make([]byte, KeySize)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	k, err := ParseKey(base64.StdEncoding.EncodeToString(b))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestRoundTrip(t *testing.T) {
	k := newKey(t)
	const link = "https://example.invalid/workflows/abc?sig=secret"
	a, err := k.Seal(link, "a")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := k.Seal(link, "a")
	if !strings.HasPrefix(a, Prefix) || strings.Contains(a, "secret") || a == b {
		t.Fatalf("sealed value %q: want the prefix, no plain text, a new nonce each time", a)
	}
	got, sealed, err := k.Open(a, "a")
	if err != nil || !sealed || got != link {
		t.Fatalf("Open = %q, %v, %v", got, sealed, err)
	}
}

func TestPlainPassesThrough(t *testing.T) {
	got, sealed, err := newKey(t).Open("https://example.invalid/x", "a")
	if err != nil || sealed || got != "https://example.invalid/x" {
		t.Fatalf("Open = %q, %v, %v", got, sealed, err)
	}
	if got, sealed, err := Key(nil).Open("plain", "a"); err != nil || sealed || got != "plain" {
		t.Fatalf("no key, plain value: %q, %v, %v", got, sealed, err)
	}
}

func TestWrongKeyAndNoKey(t *testing.T) {
	v, _ := newKey(t).Seal("x", "a")
	if _, sealed, err := newKey(t).Open(v, "a"); !errors.Is(err, ErrCantOpen) || !sealed {
		t.Fatalf("wrong key: %v, %v", sealed, err)
	}
	if _, _, err := Key(nil).Open(v, "a"); !errors.Is(err, ErrNoKey) {
		t.Fatalf("no key: %v", err)
	}
	if _, err := Key(nil).Seal("x", "a"); !errors.Is(err, ErrNoKey) {
		t.Fatalf("seal without key: %v", err)
	}
}

func TestTamperedValue(t *testing.T) {
	k := newKey(t)
	v, _ := k.Seal("some link", "a")
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(v, Prefix))
	raw[len(raw)-1] ^= 1
	if _, _, err := k.Open(Prefix+base64.StdEncoding.EncodeToString(raw), "a"); !errors.Is(err, ErrCantOpen) {
		t.Fatalf("tampered: %v", err)
	}
	for _, bad := range []string{Prefix, Prefix + "!!", Prefix + "AAAA"} {
		if _, _, err := k.Open(bad, "a"); !errors.Is(err, ErrCantOpen) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestParseKey(t *testing.T) {
	if k, err := ParseKey("  "); k != nil || err != nil {
		t.Errorf("empty: %v, %v", k, err)
	}
	for _, bad := range []string{"not base64!", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := ParseKey(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestAValueMovedElsewhereDoesNotOpen(t *testing.T) {
	k := newKey(t)
	v, _ := k.Seal("some link", "workflow:1")
	if _, _, err := k.Open(v, "workflow:2"); !errors.Is(err, ErrCantOpen) {
		t.Fatalf("opened for another team: %v", err)
	}
	if got, _, err := k.Open(v, "workflow:1"); err != nil || got != "some link" {
		t.Fatalf("own team: %q %v", got, err)
	}
}
