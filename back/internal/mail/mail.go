// Package mail sends the emails of the product, such as the link that
// confirms an account, through an SMTP server.
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// defaultPort is the submission port, which upgrades to TLS with STARTTLS.
	defaultPort = "587"
	// implicitTLSPort is the port whose connection starts in TLS.
	implicitTLSPort = "465"
	// sendTimeout bounds one email, from the connection to the last reply of
	// the server, so a server that stops answering cannot hold a job.
	sendTimeout = 30 * time.Second
)

// Message is one email, in plain text.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender sends an email.
type Sender interface {
	Send(ctx context.Context, m Message) error
}

// SMTP sends emails through an SMTP server.
type SMTP struct {
	Host     string
	Port     string
	Username string // empty: the server asks for no login, like Mailpit
	Password string
	From     string // the address the emails come from

	implicitTLS bool           // the connection starts in TLS: FromEnv sets it for port 465
	rootCAs     *x509.CertPool // the certificates trusted; nil: the system's
}

// FromEnv reads the SMTP server from SMTP_HOST, SMTP_PORT (587 when empty),
// SMTP_USERNAME, SMTP_PASSWORD and SMTP_FROM with getenv. It returns nil,
// without an error, when SMTP_HOST is empty: no email can be sent then.
func FromEnv(getenv func(string) string) (*SMTP, error) {
	s := &SMTP{
		Host: getenv("SMTP_HOST"), Port: getenv("SMTP_PORT"),
		Username: getenv("SMTP_USERNAME"), Password: getenv("SMTP_PASSWORD"), From: getenv("SMTP_FROM"),
	}
	if s.Host == "" {
		return nil, nil
	}
	if s.Port == "" {
		s.Port = defaultPort
	}
	s.implicitTLS = s.Port == implicitTLSPort
	if !IsAddress(s.From) {
		return nil, fmt.Errorf("SMTP_FROM is %q: want one email address, such as area@example.com", s.From)
	}
	return s, nil
}

// Send sends m, within sendTimeout. Over a connection that is not encrypted,
// it sends no password: net/smtp refuses to, except to localhost.
func (s *SMTP) Send(ctx context.Context, m Message) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	data, err := s.compose(m)
	if err != nil {
		return err
	}

	addr := net.JoinHostPort(s.Host, s.Port)
	var conn net.Conn
	if s.implicitTLS {
		conn, err = (&tls.Dialer{Config: s.tlsConfig()}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connecting to %s: %w", addr, err)
	}
	defer func() { _ = conn.Close() }()
	// net/smtp takes no context: the deadline of the connection bounds every
	// exchange.
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return err
	}

	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		return fmt.Errorf("greeting %s: %w", addr, err)
	}
	defer func() { _ = c.Close() }()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(s.tlsConfig()); err != nil {
			return fmt.Errorf("starting TLS with %s: %w", addr, err)
		}
	}
	if s.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", s.Username, s.Password, s.Host)); err != nil {
			return fmt.Errorf("logging in to %s: %w", addr, err)
		}
	}
	if err := c.Mail(s.From); err != nil {
		return fmt.Errorf("sender refused by %s: %w", addr, err)
	}
	if err := c.Rcpt(m.To); err != nil {
		return fmt.Errorf("recipient refused by %s: %w", addr, err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("sending to %s: %w", addr, err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("sending to %s: %w", addr, err)
	}
	// Once the server accepted the data, the email is sent: a failed QUIT
	// must not make the job send it again.
	if err := w.Close(); err != nil {
		return fmt.Errorf("sending to %s: %w", addr, err)
	}
	_ = c.Quit()
	return nil
}

// tlsConfig checks that the server's certificate names s.Host.
func (s *SMTP) tlsConfig() *tls.Config {
	return &tls.Config{ServerName: s.Host, RootCAs: s.rootCAs}
}

// compose writes m as an RFC 5322 message from s.From, with the headers a
// server that relays it expects: Date and Message-ID.
func (s *SMTP) compose(m Message) ([]byte, error) {
	if strings.ContainsAny(m.To+m.Subject, "\r\n") {
		return nil, errors.New("a header of the email holds a line break")
	}
	domain := s.From[strings.LastIndexByte(s.From, '@')+1:]
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", s.From)
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%s@%s>\r\n", rand.Text(), domain)
	WriteMessage(&b, m.To, m.Subject, strings.ReplaceAll(m.Body, "\n", "\r\n"))
	return b.Bytes(), nil
}

// IsAddress reports whether s is one bare email address, such as
// name@example.com. mail.ParseAddress also accepts a display name
// ("Bob <bob@example.com>"), angle brackets and comments without an error;
// comparing what it parsed with s refuses them. It refuses U+0000 anywhere.
func IsAddress(s string) bool {
	addr, err := mail.ParseAddress(s)
	return err == nil && addr.Name == "" && addr.Address == s
}

// maxWordBytes is the text one encoded word of a subject carries: its line
// stays far under the 998 bytes RFC 5322 allows.
const maxWordBytes = 45

// WriteMessage writes to b the part every email of AREA shares: To, the
// subject as folded RFC 2047 encoded words, and body as UTF-8
// quoted-printable. to and subject must hold no line break: the caller refuses
// or removes them.
func WriteMessage(b *bytes.Buffer, to, subject, body string) {
	fmt.Fprintf(b, "To: %s\r\n", to)
	fmt.Fprintf(b, "Subject: %s\r\n", encodeWords(subject))
	b.WriteString("MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	w := quotedprintable.NewWriter(b)
	_, _ = w.Write([]byte(body)) // a bytes.Buffer does not fail
	_ = w.Close()
}

// encodeWords writes s as RFC 2047 encoded words of at most maxWordBytes
// bytes, never cutting a character, one per folded line, whatever s holds:
// mime.QEncoding leaves ASCII as it is, so a long ASCII subject would stay on
// one line longer than RFC 5322 allows.
func encodeWords(s string) string {
	var words []string
	for s != "" {
		n := 0
		for n < len(s) {
			_, size := utf8.DecodeRuneInString(s[n:])
			if n+size > maxWordBytes {
				break
			}
			n += size
		}
		words = append(words, "=?utf-8?b?"+base64.StdEncoding.EncodeToString([]byte(s[:n]))+"?=")
		s = s[n:]
	}
	return strings.Join(words, "\r\n ")
}
