package card

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/healthmodels"
)

// The Resolve link (docs/contributing/design/teams-card.md, "Resolve a card left open"): the card carries, signed, what the plugin
// needs to close it without a record: the card's key in the store and the channel's reference to the message. The
// token is one base64url parameter (no slashes, no "&": Teams keeps the link).

// Claims are what a Resolve link says about its card.
type Claims struct {
	// Key is the card's key in the records: the channel kind and the team's group (TeamGroup)
	Key string `json:"k"`
	// Ref is the channel's reference to the message
	Ref Ref `json:"r"`
	// Expires is when the link stops working (Unix seconds), ResolveTTL after the card was last drawn
	Expires int64 `json:"x"`
}

// Signer signs and checks Resolve tokens with an HMAC key derived from a secret (the state encryption key, a plugin
// setting, so the links work with any bot, a managed identity's included, and survive a lost state).
type Signer struct {
	key []byte
	// now is the clock (the tests set it)
	now func() time.Time
}

// ResolveTTL is how long a Resolve link works after the card's last notification. The watcher gives a card that is
// still open a new link before the term ends (ResolveRenewBefore). A link pasted somewhere it should not be does not
// stay good forever.
const ResolveTTL = 30 * 24 * time.Hour

// ResolveRenewBefore is how long before a link expires the watcher gives an open card a new one.
const ResolveRenewBefore = 3 * 24 * time.Hour

// NewSigner is the signer for the secret, with a key derived from it, so the secret itself signs nothing; nil for "".
func NewSigner(secret string) *Signer {
	if secret == "" {
		return nil
	}
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("azxmod-healthmodels resolve link v1"))
	return &Signer{key: m.Sum(nil), now: time.Now}
}

// Errors of Verify, which the page tells apart.
var (
	ErrToken     = errors.New("the link is damaged or incomplete")
	ErrSignature = errors.New("the link is not signed by this Grafana: it was altered, or the state encryption key changed after the card was posted")
	ErrExpired   = errors.New("the link has expired: open the card's newest version in the chat")
)

// Sign is the token of the claims.
func (s *Signer) Sign(c Claims, issued time.Time) string {
	c.Expires = issued.Add(ResolveTTL).Unix()
	body, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(body) + "." + base64.RawURLEncoding.EncodeToString(s.mac(body))
}

func (s *Signer) mac(body []byte) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write(body)
	return m.Sum(nil)
}

// Verify reads the claims of a token and checks its signature.
func (s *Signer) Verify(token string) (Claims, error) {
	var c Claims
	enc, encSig, ok := strings.Cut(token, ".")
	if !ok {
		return c, ErrToken
	}
	body, err1 := base64.RawURLEncoding.DecodeString(enc)
	sig, err2 := base64.RawURLEncoding.DecodeString(encSig)
	if err1 != nil || err2 != nil || len(body) == 0 || len(sig) == 0 {
		return c, ErrToken
	}
	if s == nil || !hmac.Equal(sig, s.mac(body)) {
		return c, ErrSignature
	}
	if err := json.Unmarshal(body, &c); err != nil || c.Key == "" || len(c.Ref.ID) == 0 {
		return c, ErrToken
	}
	if c.Expires == 0 {
		return c, ErrToken
	}
	if s.now().Unix() > c.Expires {
		return c, ErrExpired
	}
	return c, nil
}

// Closed is a card closed by someone with its Resolve button: who and when. NoRecord: the plugin had no record of the
// card (or has a newer one in its place), so a short card that says so replaces it.
type Closed struct {
	By       string    `json:"by"`
	At       time.Time `json:"at"`
	NoRecord bool      `json:"noRecord,omitempty"`
	// Replaced: the message is an older card of a group that has a newer one
	Replaced bool `json:"replaced,omitempty"`
	// Reason is what the person said when they resolved a card from the app (optional)
	Reason string `json:"reason,omitempty"`
	// Why is set when the card was closed for a reason (Why), not by a person: By is empty then
	Why Why `json:"why,omitempty"`
}

// orphanText is what the short card says.
func (c Closed) orphanText() string {
	if c.Replaced {
		return "Closed by " + c.By + ". A newer card replaced this one."
	}
	return "Closed by " + c.By + ". Grafana had no record of this card."
}

// ClosedLine is the thread's line for a card closed with Resolve.
func ClosedLine(title, by string) ThreadLine {
	return ThreadLine{Text: threadTitle(title) + "Closed by " + by + "; the alert had stopped", Icon: "CheckmarkCircle", Color: "Good"}
}

// ResolvedLine is the thread's line for a card resolved from the app (Handle...), whether or not its alert had stopped:
// "Resolved manually by <by>" and the reason, when one was given. What people typed is escaped: a reason is text, never a link.
func ResolvedLine(title, by, reason string) ThreadLine {
	text := threadTitle(title) + "Resolved manually by " + healthmodels.EscapeMarkdown(by)
	if reason != "" {
		text += ": " + healthmodels.EscapeMarkdown(reason)
	}
	return ThreadLine{Text: text, Icon: "CheckmarkCircle", Color: "Good"}
}

// threadTitle is the entity's name as a line starts with it ("Chat  "), "" without one.
func threadTitle(title string) string {
	if title == "" {
		return ""
	}
	return title + "  "
}
