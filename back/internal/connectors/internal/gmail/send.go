package gmail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/EwanCz/Area/back/internal/httpclient"
	"github.com/EwanCz/Area/back/internal/node"
)

const (
	paramTo      = "to"
	paramSubject = "subject"
	paramBody    = "body"
	keyMessageID = "message_id"

	// maxAnswer bounds what is read of Gmail's answer: an id, or an error.
	maxAnswer = 64 << 10
	// maxWordBytes is the text one encoded word of the subject carries: its
	// line stays far under the 998 bytes RFC 5322 allows.
	maxWordBytes = 45
)

var sendDefinition = node.Definition{
	Type:        Service.ID + ".send_email",
	Kind:        node.KindReaction,
	Name:        "Send an email",
	Description: "Sends an email from your Gmail account.",
	Params: []node.Param{
		{Name: paramTo, Type: node.TypeString, Required: true, Description: "One email address."},
		{Name: paramSubject, Type: node.TypeString, Required: true, Description: "One line."},
		{Name: paramBody, Type: node.TypeString, Description: "Plain text."},
	},
	Keys: []string{keyMessageID},
}

// SendEmail is the node gmail.send_email: it sends a plain-text email from the
// user's Gmail account to one recipient. Gmail fills the From header with the
// account the token belongs to.
//
// No client text reaches a header as it is: the recipient is parsed by
// net/mail and written back from the parsed address, the subject is put on one
// line and always written as encoded words, the body goes in the body.
type SendEmail struct {
	endpoint string // tests replace it
}

// NewSendEmail returns the node that calls Gmail's users.messages.send.
func NewSendEmail() SendEmail {
	return SendEmail{endpoint: "https://gmail.googleapis.com/gmail/v1/users/me/messages/send"}
}

func (SendEmail) Definition() node.Definition { return sendDefinition }

// Validate refuses a literal recipient that is not one email address and a
// subject that holds a line break; node.CheckParams refuses a value that is
// not text. A recipient holding
// a {{ }} reference is checked only by Execute, once resolved. A valid address
// may still not exist (a@localhost passes): Gmail then delivers a bounce to
// the user's inbox.
func (SendEmail) Validate(params node.Values) []node.FieldError {
	errs := node.CheckParams(sendDefinition, params)
	texts, _ := texts(params) // CheckParams already refused what is not text
	if to, ok := texts[paramTo]; ok && !node.HasReference(to) {
		if _, err := mail.ParseAddress(to); err != nil {
			errs = append(errs, node.FieldError{Param: paramTo, Message: "is not one email address"})
		}
	}
	if strings.ContainsAny(texts[paramSubject], "\r\n") {
		errs = append(errs, node.FieldError{Param: paramSubject, Message: "is one line; it holds a line break"})
	}
	return errs
}

// texts returns the parameters given as text, and an error for each given
// parameter that is not text. A parameter left out, null or empty is absent.
func texts(params node.Values) (map[string]string, []node.FieldError) {
	texts := make(map[string]string, len(sendDefinition.Params))
	var errs []node.FieldError
	for _, p := range sendDefinition.Params {
		if node.Missing(params, p.Name) {
			continue
		}
		text, ok := params[p.Name].(string)
		if !ok {
			errs = append(errs, node.FieldError{Param: p.Name, Message: "is not text"})
			continue
		}
		texts[p.Name] = text
	}
	return texts, errs
}

// Execute sends the email and publishes the id Gmail gives it. It never
// retries: Gmail takes no idempotency key, and a timeout or an error answer
// does not prove the email was not sent, so a retry could send it twice.
func (s SendEmail) Execute(ctx context.Context, in node.Input) (node.Values, error) {
	texts, errs := texts(in.Params) // a missing body is empty
	if len(errs) > 0 {
		return nil, fmt.Errorf("gmail: %w", errs[0])
	}
	// A value substituted at run time was never checked.
	to, err := mail.ParseAddress(texts[paramTo])
	if err != nil {
		return nil, fmt.Errorf("gmail: %s is not one email address: %w", paramTo, err)
	}
	if in.Token == nil {
		return nil, errors.New("gmail: no access token for the user")
	}
	token, err := in.Token(ctx)
	if err != nil {
		return nil, fmt.Errorf("gmail: %w", err)
	}
	raw := base64.URLEncoding.EncodeToString(message(to, texts[paramSubject], texts[paramBody]))
	payload, err := json.Marshal(map[string]string{"raw": raw})
	if err != nil {
		return nil, fmt.Errorf("gmail: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("gmail: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token) // never in the url: a *url.Error holds it
	res, err := in.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("gmail: %w", httpclient.Explain(ctx, in.HTTP, err))
	}
	defer func() { _ = res.Body.Close() }()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return nil, fmt.Errorf("gmail: reading its answer: %w", httpclient.Explain(ctx, in.HTTP, err))
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gmail answered %d (%s)", res.StatusCode, reason(answer))
	}
	var sent struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(answer, &sent); err != nil || sent.ID == "" {
		return nil, errors.New("gmail answered 200 without the id of the message")
	}
	return node.Values{keyMessageID: sent.ID}, nil
}

// reason reads the reason of Google's error body, or says there is none.
func reason(answer []byte) string {
	var body struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if json.Unmarshal(answer, &body) != nil || len(body.Error.Errors) == 0 || body.Error.Errors[0].Reason == "" {
		return "no reason given"
	}
	return body.Error.Errors[0].Reason
}

// message builds the RFC 5322 message: one recipient, a subject, a plain-text
// body.
func message(to *mail.Address, subject, body string) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "To: %s\r\n", to.String())
	fmt.Fprintf(&b, "Subject: %s\r\n", encodeWords(oneLine(subject)))
	b.WriteString("MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n" +
		"Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	w := quotedprintable.NewWriter(&b)
	_, _ = w.Write([]byte(body)) // a bytes.Buffer does not fail
	_ = w.Close()
	return b.Bytes()
}

// oneLine replaces every run of control characters, line breaks and tabs
// included, by one space: a value substituted at run time cannot add a header.
func oneLine(s string) string {
	return strings.Join(strings.FieldsFunc(s, unicode.IsControl), " ")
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
