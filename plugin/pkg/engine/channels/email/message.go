package email

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"time"

	"github.com/azxmod/grafana-health-models/pkg/engine/notify/card"
)

// envelope is what a message needs besides its content.
type envelope struct {
	from      mail.Address
	to        []string
	messageID string
	// inReplyTo is the thread's first message ("": this one starts the thread)
	inReplyTo string
	at        time.Time
}

// foldAddresses is the To header's value with the addresses on lines of at most about 70 characters, folded after a
// comma (RFC 5322 allows 998 characters per line and asks for 78): twenty addresses don't make one long line.
func foldAddresses(to []string) string {
	var b strings.Builder
	line := len("To: ")
	for i, a := range to {
		switch {
		case i == 0:
		case line+len(", ")+len(a) > 70:
			b.WriteString(",\r\n ")
			line = 1
		default:
			b.WriteString(", ")
			line += 2
		}
		b.WriteString(a)
		line += len(a)
	}
	return b.String()
}

// build is the raw message: headers, then a multipart/related whose first part is the plain-text and HTML
// alternatives and whose second, when there is an image, is the PNG inline (Content-ID, which the HTML shows as cid:).
func build(env envelope, subject string, e card.Email) ([]byte, error) {
	var b bytes.Buffer
	h := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	h("From", env.from.String())
	h("To", foldAddresses(env.to))
	// Go separates the encoded words with a space; each goes on a line of its own, as RFC 5322 folds headers
	h("Subject", strings.ReplaceAll(mime.QEncoding.Encode("utf-8", subject), "?= =?", "?=\r\n =?"))
	h("Date", env.at.UTC().Format(time.RFC1123Z))
	h("Message-ID", env.messageID)
	if env.inReplyTo != "" {
		h("In-Reply-To", env.inReplyTo)
		h("References", env.inReplyTo)
	}
	h("Auto-Submitted", "auto-generated")
	h("MIME-Version", "1.0")

	related := multipart.NewWriter(&b)
	h("Content-Type", `multipart/related; type="multipart/alternative"; boundary=`+related.Boundary())
	b.WriteString("\r\n")

	var altBody bytes.Buffer
	alt := multipart.NewWriter(&altBody)
	for _, p := range []struct{ typ, body string }{{"text/plain", e.Text}, {"text/html", e.HTML}} {
		w, err := alt.CreatePart(textproto.MIMEHeader{"Content-Type": {p.typ + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return nil, err
		}
		q := quotedprintable.NewWriter(w)
		_, _ = q.Write([]byte(p.body))
		_ = q.Close()
	}
	if err := alt.Close(); err != nil {
		return nil, err
	}
	part, err := related.CreatePart(textproto.MIMEHeader{"Content-Type": {`multipart/alternative; boundary=` + alt.Boundary()}})
	if err != nil {
		return nil, err
	}
	_, _ = part.Write(altBody.Bytes())

	if len(e.Image) > 0 {
		w, err := related.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {`image/png; name="graph.png"`},
			"Content-Transfer-Encoding": {"base64"},
			"Content-ID":                {"<" + card.EmailImageCID + ">"},
			"Content-Disposition":       {`inline; filename="graph.png"`},
		})
		if err != nil {
			return nil, err
		}
		enc := base64.StdEncoding.EncodeToString(e.Image)
		for len(enc) > 76 {
			_, _ = w.Write([]byte(enc[:76] + "\r\n"))
			enc = enc[76:]
		}
		_, _ = w.Write([]byte(enc + "\r\n"))
	}
	if err := related.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
