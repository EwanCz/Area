package mail

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

// fakeServer is an SMTP server on localhost that keeps the commands and the
// data it received. Without a certificate it offers neither TLS nor a login,
// like Mailpit; with one, it speaks TLS and asks for a login, like Gmail.
type fakeServer struct {
	addr     string
	received chan string      // the commands then the data of each email
	silent   bool             // accepts the connection and never answers
	cert     *tls.Certificate // nil: no TLS
	implicit bool             // with cert: TLS from the first byte, as on port 465; else STARTTLS
}

func newFakeServer(t *testing.T, silent bool) *fakeServer {
	t.Helper()
	return start(t, &fakeServer{silent: silent})
}

// newSecureServer starts a server that speaks TLS, from the first byte when
// implicit, and returns the pool that trusts its certificate.
func newSecureServer(t *testing.T, implicit bool) (*fakeServer, *x509.CertPool) {
	t.Helper()
	// httptest's certificate names 127.0.0.1, the address of the server.
	h := httptest.NewUnstartedServer(nil)
	h.StartTLS()
	t.Cleanup(h.Close)
	pool := x509.NewCertPool()
	pool.AddCert(h.Certificate())
	return start(t, &fakeServer{cert: &h.TLS.Certificates[0], implicit: implicit}), pool
}

func start(t *testing.T, s *fakeServer) *fakeServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	s.addr = ln.Addr().String()
	s.received = make(chan string, 1)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

func (s *fakeServer) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	if s.silent {
		_, _ = io.Copy(io.Discard, conn)
		return
	}
	var got strings.Builder
	secure := false
	if s.cert != nil && s.implicit {
		conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*s.cert}})
		secure = true
		got.WriteString("TLS\n")
	}
	tp := textproto.NewConn(conn)
	_ = tp.PrintfLine("220 fake ESMTP")
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		switch verb {
		case "EHLO", "HELO":
			_ = tp.PrintfLine("250-fake")
			if s.cert != nil && !secure {
				_ = tp.PrintfLine("250-STARTTLS")
			}
			if s.cert != nil {
				_ = tp.PrintfLine("250-AUTH PLAIN")
			}
			_ = tp.PrintfLine("250 8BITMIME")
		case "STARTTLS":
			_ = tp.PrintfLine("220 ready")
			conn = tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{*s.cert}})
			tp = textproto.NewConn(conn)
			secure = true
			got.WriteString("TLS\n")
		case "AUTH":
			// AUTH PLAIN <base64 of "\x00user\x00password">
			fields := strings.Fields(line)
			raw, _ := base64.StdEncoding.DecodeString(fields[len(fields)-1])
			parts := strings.Split(string(raw), "\x00")
			fmt.Fprintf(&got, "AUTH %s %s\n", parts[1], parts[2])
			_ = tp.PrintfLine("235 accepted")
		case "MAIL", "RCPT":
			got.WriteString(line + "\n")
			_ = tp.PrintfLine("250 OK")
		case "DATA":
			_ = tp.PrintfLine("354 go ahead")
			data, err := tp.ReadDotBytes()
			if err != nil {
				return
			}
			got.Write(data)
			_ = tp.PrintfLine("250 queued")
			s.received <- got.String()
		case "QUIT":
			_ = tp.PrintfLine("221 bye")
			return
		default:
			_ = tp.PrintfLine("502 unknown")
		}
	}
}

func smtpOf(t *testing.T, s *fakeServer) *SMTP {
	t.Helper()
	host, port, err := net.SplitHostPort(s.addr)
	if err != nil {
		t.Fatal(err)
	}
	return &SMTP{Host: host, Port: port, From: "area@example.com"}
}

func TestSendDeliversAPlainTextEmailInUTF8(t *testing.T) {
	t.Parallel()
	server := newFakeServer(t, false)
	m := Message{To: "bob@example.com", Subject: "Confirmez votre compte AREA", Body: "Bonjour bob,\nle lien expire à 15 h.\n"}
	if err := smtpOf(t, server).Send(t.Context(), m); err != nil {
		t.Fatalf("Send() = %v, want nil", err)
	}
	got := <-server.received
	head, body, ok := strings.Cut(got, "\n\n")
	if !ok {
		t.Fatalf("no blank line between the headers and the body in %q", got)
	}
	for _, want := range []string{"MAIL FROM:<area@example.com>", "RCPT TO:<bob@example.com>", "From: area@example.com", "To: bob@example.com", "Content-Type: text/plain; charset=utf-8"} {
		if !strings.Contains(head, want) {
			t.Errorf("headers lack %q:\n%s", want, head)
		}
	}
	msg, err := textproto.NewReader(bufio.NewReader(strings.NewReader(got[strings.Index(got, "From:"):]))).ReadMIMEHeader()
	if err != nil {
		t.Fatal(err)
	}
	if subject, err := new(mime.WordDecoder).DecodeHeader(msg.Get("Subject")); err != nil || subject != m.Subject {
		t.Errorf("Subject = %q, %v; want %q", subject, err, m.Subject)
	}
	decoded, err := io.ReadAll(quotedprintable.NewReader(strings.NewReader(body)))
	if err != nil {
		t.Fatal(err)
	}
	// ReadDotBytes turns the CRLF line ends Send writes back into LF.
	if string(decoded) != m.Body {
		t.Errorf("body = %q, want %q", decoded, m.Body)
	}
}

func TestSendStartsTLSWhenOfferedBeforeItLogsIn(t *testing.T) {
	t.Parallel()
	server, pool := newSecureServer(t, false)
	s := smtpOf(t, server)
	s.Username, s.Password, s.rootCAs = "area@example.com", "app password", pool
	if err := s.Send(t.Context(), Message{To: "bob@example.com", Subject: "s", Body: "b"}); err != nil {
		t.Fatalf("Send() = %v, want nil", err)
	}
	want := "TLS\nAUTH area@example.com app password\nMAIL FROM:<area@example.com>"
	if got := <-server.received; !strings.HasPrefix(got, want) {
		t.Errorf("the server received %q, want TLS, then the login, then the email: %q", got, want)
	}
}

func TestSendSpeaksTLSFromTheFirstByteOnPort465(t *testing.T) {
	t.Parallel()
	server, pool := newSecureServer(t, true)
	s := smtpOf(t, server)
	s.implicitTLS, s.rootCAs = true, pool
	if err := s.Send(t.Context(), Message{To: "bob@example.com", Subject: "s", Body: "b"}); err != nil {
		t.Fatalf("Send() = %v, want nil", err)
	}
	if got := <-server.received; !strings.HasPrefix(got, "TLS\nMAIL FROM:") {
		t.Errorf("the server received %q, want the email over TLS from the start", got)
	}
}

func TestSendRefusesAServerWhoseCertificateIsNotTrusted(t *testing.T) {
	t.Parallel()
	server, _ := newSecureServer(t, false)
	s := smtpOf(t, server) // the system's certificates do not trust httptest's
	s.Username, s.Password = "area@example.com", "app password"
	err := s.Send(t.Context(), Message{To: "bob@example.com", Subject: "s", Body: "b"})
	if err == nil || !strings.Contains(err.Error(), "starting TLS") {
		t.Fatalf("Send() = %v, want an error from starting TLS, before the password is sent", err)
	}
}

func TestSendGivesUpOnAServerThatNeverAnswers(t *testing.T) {
	t.Parallel()
	server := newFakeServer(t, true)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	err := smtpOf(t, server).Send(ctx, Message{To: "bob@example.com", Subject: "s", Body: "b"})
	if err == nil {
		t.Fatal("Send() = nil, want an error")
	}
	// 200 ms for the deadline, and 2 s to spare for a slow machine: far
	// short of sendTimeout (30 s), which would be the wait without it.
	if elapsed := time.Since(start); elapsed > 2200*time.Millisecond {
		t.Errorf("Send() returned after %v, want about 200 ms", elapsed)
	}
}

func TestSendRefusesALineBreakInAHeader(t *testing.T) {
	t.Parallel()
	server := newFakeServer(t, false)
	for _, m := range []Message{
		{To: "bob@example.com\r\nBcc: eve@example.com", Subject: "s", Body: "b"},
		{To: "bob@example.com", Subject: "s\nBcc: eve@example.com", Body: "b"},
	} {
		if err := smtpOf(t, server).Send(t.Context(), m); err == nil {
			t.Errorf("Send(%q, %q) = nil, want an error", m.To, m.Subject)
		}
	}
}

func TestFromEnvReadsTheServerAndRefusesAFromThatIsNotOneAddress(t *testing.T) {
	t.Parallel()
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }

	if s, err := FromEnv(env(nil)); s != nil || err != nil {
		t.Errorf("FromEnv() without SMTP_HOST = %+v, %v; want nil, nil", s, err)
	}
	s, err := FromEnv(env(map[string]string{"SMTP_HOST": "smtp.example.com", "SMTP_FROM": "area@example.com"}))
	if err != nil || s.Port != "587" || s.implicitTLS || s.From != "area@example.com" {
		t.Errorf("FromEnv() = %+v, %v; want port 587, STARTTLS and the From", s, err)
	}
	s, err = FromEnv(env(map[string]string{"SMTP_HOST": "smtp.example.com", "SMTP_PORT": "465", "SMTP_FROM": "area@example.com"}))
	if err != nil || !s.implicitTLS {
		t.Errorf("FromEnv(SMTP_PORT=465) = %+v, %v; want TLS from the first byte", s, err)
	}
	for _, from := range []string{"", "AREA <area@example.com>", "not an address"} {
		if _, err := FromEnv(env(map[string]string{"SMTP_HOST": "smtp.example.com", "SMTP_FROM": from})); err == nil || !strings.Contains(err.Error(), "SMTP_FROM") {
			t.Errorf("FromEnv(SMTP_FROM=%q) error = %v, want one naming SMTP_FROM", from, err)
		}
	}
}
