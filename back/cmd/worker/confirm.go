package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"

	"github.com/riverqueue/river"

	"github.com/EwanCz/Area/back/internal/envvar"
	"github.com/EwanCz/Area/back/internal/mail"
	"github.com/EwanCz/Area/back/internal/users"
)

// errNoSMTP cancels a confirmation job when no SMTP server is set: trying
// again cannot help.
var errNoSMTP = errors.New("SMTP_HOST is not set: no confirmation email can be sent")

// readMail reads the SMTP server and CONFIRMATION_URL, the web page the link
// of a confirmation email opens, with getenv. Without SMTP_HOST it returns a
// nil sender and no error: the confirmation jobs are then cancelled.
func readMail(getenv func(string) string) (mail.Sender, string, error) {
	smtp, err := mail.FromEnv(getenv)
	if err != nil || smtp == nil {
		return nil, "", err
	}
	link := getenv("CONFIRMATION_URL")
	if err := envvar.CheckAddress("CONFIRMATION_URL", link); err != nil {
		return nil, "", err
	}
	return smtp, link, nil
}

// confirmationWorker works the send-confirmation job: it draws the token of a
// new link for the account, then emails the link. Each attempt draws its own
// token, so the link of a failed attempt never works.
type confirmationWorker struct {
	river.WorkerDefaults[users.ConfirmationArgs]
	accounts *users.Store
	sender   mail.Sender // nil when no SMTP server is set
	link     string      // the page the link opens, without its query
	logger   *slog.Logger
}

// Work returns an error when the email could not be sent, so the queue tries
// again, and nil when the account waits for no link anymore.
func (w *confirmationWorker) Work(ctx context.Context, job *river.Job[users.ConfirmationArgs]) error {
	if w.sender == nil {
		return river.JobCancel(errNoSMTP)
	}
	c, err := w.accounts.IssueConfirmation(ctx, job.Args.UserID)
	if errors.Is(err, users.ErrNothingToConfirm) {
		w.logger.Info("confirmation email not sent: the account waits for none", "job_id", job.ID, "user_id", job.Args.UserID)
		return nil
	}
	if err != nil {
		return err
	}
	if err := w.sender.Send(ctx, confirmationEmail(c, job.Args.Language, w.link)); err != nil {
		return fmt.Errorf("sending the confirmation email of user %s: %w", job.Args.UserID, err)
	}
	w.logger.Info("confirmation email sent", "job_id", job.ID, "user_id", job.Args.UserID, "expires_at", c.ExpiresAt)
	return nil
}

// confirmationTexts are the subject and the body of the email in each
// language; the body takes the username, the link and the lifetime in minutes.
var confirmationTexts = map[users.Language]struct{ subject, body string }{
	users.English: {
		subject: "Confirm your AREA account",
		body: "Hello %s,\n\nOpen this link to confirm your AREA account:\n%s\n\n" +
			"The link works once, for %d minutes. Once it expired, the page it opens lets you ask for a new one.\n\n" +
			"If you did not sign up to AREA, ignore this email.\n",
	},
	users.French: {
		subject: "Confirmez votre compte AREA",
		body: "Bonjour %s,\n\nOuvrez ce lien pour confirmer votre compte AREA :\n%s\n\n" +
			"Le lien fonctionne une fois, pendant %d minutes. Une fois expiré, la page qu'il ouvre permet d'en demander un nouveau.\n\n" +
			"Si vous ne vous êtes pas inscrit à AREA, ignorez cet email.\n",
	},
}

// confirmationEmail is the email that carries the link of c, in lang, or in
// English when the job names a language that has no text.
func confirmationEmail(c users.Confirmation, lang users.Language, page string) mail.Message {
	text, ok := confirmationTexts[lang]
	if !ok {
		text = confirmationTexts[users.English]
	}
	link := page + "?" + url.Values{"token": {c.Token}}.Encode()
	minutes := int(users.ConfirmationLifetime.Minutes())
	return mail.Message{To: c.Email, Subject: text.subject, Body: fmt.Sprintf(text.body, c.Username, link, minutes)}
}
