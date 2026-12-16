package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/dbtest"
	"github.com/EwanCz/Area/back/internal/mail"
	"github.com/EwanCz/Area/back/internal/users"
)

// outbox keeps the emails it is asked to send, or fails them all with err.
type outbox struct {
	sent []mail.Message
	err  error
}

func (o *outbox) Send(_ context.Context, m mail.Message) error {
	if o.err != nil {
		return o.err
	}
	o.sent = append(o.sent, m)
	return nil
}

const confirmPage = "http://localhost:5173/confirm"

// signedUp returns a store with bob signed up, unconfirmed, and a worker that
// sends through box.
func signedUp(t *testing.T, box *outbox) (*users.Store, users.User, *confirmationWorker) {
	t.Helper()
	store := dbtest.UserStore(t, dbtest.MigratedDB(t))
	u, err := store.SignUp(t.Context(), "bob", "bob@example.com", "password1", users.English)
	if err != nil {
		t.Fatal(err)
	}
	w := &confirmationWorker{accounts: store, sender: box, link: confirmPage, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return store, u, w
}

// tokenOf returns the token of the link in m.
func tokenOf(t *testing.T, m mail.Message) string {
	t.Helper()
	link := regexp.MustCompile(`http://\S+`).FindString(m.Body)
	u, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(link, confirmPage+"?token=") {
		t.Fatalf("link %q in %q, want one to %s with a token", link, m.Body, confirmPage)
	}
	return u.Query().Get("token")
}

func TestTheJobEmailsALinkThatConfirmsTheAccount(t *testing.T) {
	box := &outbox{}
	store, u, w := signedUp(t, box)

	if err := w.Work(t.Context(), job(users.ConfirmationArgs{UserID: u.ID, Language: users.French})); err != nil {
		t.Fatalf("Work = %v, want nil", err)
	}
	if len(box.sent) != 1 {
		t.Fatalf("%d emails sent, want 1", len(box.sent))
	}
	m := box.sent[0]
	if m.To != "bob@example.com" || m.Subject != "Confirmez votre compte AREA" || !strings.Contains(m.Body, "Bonjour bob") || !strings.Contains(m.Body, "15 minutes") {
		t.Errorf("email = %+v, want the French one to bob@example.com saying 15 minutes", m)
	}
	if err := store.Confirm(t.Context(), tokenOf(t, m)); err != nil {
		t.Errorf("Confirm(the token of the email) = %v, want nil", err)
	}
}

func TestTheJobOfALanguageWithoutTextWritesInEnglish(t *testing.T) {
	box := &outbox{}
	_, u, w := signedUp(t, box)
	if err := w.Work(t.Context(), job(users.ConfirmationArgs{UserID: u.ID, Language: "de"})); err != nil {
		t.Fatal(err)
	}
	if len(box.sent) != 1 || box.sent[0].Subject != "Confirm your AREA account" {
		t.Errorf("emails = %+v, want the English one", box.sent)
	}
}

func TestAFailedSendingIsTriedAgainAndOnlyItsOwnLinkWorks(t *testing.T) {
	box := &outbox{err: errors.New("connection refused")}
	store, u, w := signedUp(t, box)
	args := job(users.ConfirmationArgs{UserID: u.ID, Language: users.English})

	if err := w.Work(t.Context(), args); err == nil || !strings.Contains(err.Error(), "connection refused") {
		t.Fatalf("Work = %v, want the error of the sending, for the queue to try again", err)
	}
	box.err = nil
	if err := w.Work(t.Context(), args); err != nil {
		t.Fatalf("Work, second attempt = %v, want nil", err)
	}
	if err := store.Confirm(t.Context(), tokenOf(t, box.sent[0])); err != nil {
		t.Errorf("Confirm(the token of the email that left) = %v, want nil", err)
	}
}

func TestTheJobSendsNothingToAConfirmedAccount(t *testing.T) {
	box := &outbox{}
	store, u, w := signedUp(t, box)
	c, err := store.IssueConfirmation(t.Context(), u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Confirm(t.Context(), c.Token); err != nil {
		t.Fatal(err)
	}
	if err := w.Work(t.Context(), job(users.ConfirmationArgs{UserID: u.ID, Language: users.English})); err != nil {
		t.Fatalf("Work = %v, want nil", err)
	}
	if len(box.sent) != 0 {
		t.Errorf("%d emails sent, want none", len(box.sent))
	}
}

func TestWithoutSMTPTheJobIsCancelledRatherThanTriedAgain(t *testing.T) {
	_, u, w := signedUp(t, &outbox{})
	w.sender = nil
	err := w.Work(t.Context(), job(users.ConfirmationArgs{UserID: u.ID, Language: users.English}))
	var cancelled *river.JobCancelError
	if !errors.As(err, &cancelled) || !errors.Is(err, errNoSMTP) {
		t.Errorf("Work = %v, want a cancellation naming SMTP_HOST", err)
	}
}

func TestReadMailNeedsAnAddressForTheLinkOnlyWhenEmailsAreSent(t *testing.T) {
	for _, tt := range []struct {
		name    string
		vars    map[string]string
		sends   bool
		refused string
	}{
		{name: "no SMTP server", vars: map[string]string{"CONFIRMATION_URL": "not read"}},
		{name: "Mailpit", vars: map[string]string{"SMTP_HOST": "mailpit", "SMTP_PORT": "1025", "SMTP_FROM": "area@localhost", "CONFIRMATION_URL": confirmPage}, sends: true},
		{name: "no page for the link", vars: map[string]string{"SMTP_HOST": "mailpit", "SMTP_FROM": "area@localhost"}, refused: "CONFIRMATION_URL"},
		{name: "a page with a query", vars: map[string]string{"SMTP_HOST": "mailpit", "SMTP_FROM": "area@localhost", "CONFIRMATION_URL": confirmPage + "?a=b"}, refused: "CONFIRMATION_URL"},
		{name: "no sender", vars: map[string]string{"SMTP_HOST": "mailpit", "CONFIRMATION_URL": confirmPage}, refused: "SMTP_FROM"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sender, link, err := readMail(func(k string) string { return tt.vars[k] })
			if tt.refused != "" {
				if err == nil || !strings.Contains(err.Error(), tt.refused) {
					t.Fatalf("readMail = %v, want an error naming %s", err, tt.refused)
				}
				return
			}
			if err != nil || (sender != nil) != tt.sends || tt.sends && link != confirmPage {
				t.Errorf("readMail = %v, %q, %v; want a sender %v", sender, link, err, tt.sends)
			}
		})
	}
}
