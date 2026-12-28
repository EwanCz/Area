# Gmail: send an email

The REAction `gmail.send_email` sends a plain-text email from the user's Gmail account to one recipient. It is the node `gmail.SendEmail` (`back/internal/connectors/internal/gmail/send.go`), registered in `back/internal/connectors/connectors.go`, so `GET /api/about.json` lists it under the service `gmail`. It calls Gmail's [`users.messages.send`](https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages/send) with the user's access token, through the shared HTTP client the engine gives every node (5 s to connect and 15 s for the whole call by default, [calls to third parties](overview.md#calls-to-third-parties)).

Observe it, from `back/`: `go test -v -count=1 -run TestEveryRegisteredNodeKeepsTheContract ./internal/connectors/` prints `--- PASS: TestEveryRegisteredNodeKeepsTheContract/gmail.send_email`; `about.json` is generated from the same registry (`TestGenerateServicesMirrorsTheRegistry`).

## Parameters and key

| Parameter | Required | What it takes |
|---|---|---|
| `to` | yes | one email address, with or without a name: `a@b.c`, `Bob <a@b.c>` |
| `subject` | yes | one line of text |
| `body` | no | plain text; left out, the email has an empty body |

It publishes `message_id`, the id Gmail gives the sent message, which later nodes read as `{{ <step id>.message_id }}`.

## What is refused when the workflow is saved

`Validate` makes no network call. It refuses:

- a parameter that is not text (`is not text`);
- a `to` written as is that `net/mail` does not read as exactly one address (`is not one email address`): a list `a@b.c, d@e.f`, a header slipped after the address `a@b.c\r\nBcc: x@y.z`, or no address at all. A `to` holding a `{{ }}` reference is checked when the run starts instead, once its value is known;
- a `subject` that holds a line break, `\r` or `\n`, reference or not: the break is typed by the user, who can remove it (`is one line; it holds a line break`).

The check proves the syntax of the address, never that it exists: `a@localhost` passes. A well-formed address that does not exist is accepted by Gmail, and the user receives a bounce in their inbox.

Observe it: `go test -v -count=1 -run TestSendEmailValidate ./internal/connectors/internal/gmail/` runs one case per rule above.

## How the message is built

No text of the workflow reaches a header line as it is, so a value cannot add a header such as `Bcc`:

- `to` is parsed again by `net/mail` when the run starts, since a substituted value was never checked; the run fails before any call to Google when it is not one address. The `To` header is written from the parsed address.
- The subject is put on one line, every run of control characters (line breaks, tabs) replaced by one space, then always written as RFC 2047 encoded words of at most 45 bytes, one per folded line. A substituted subject `Hi\r\nBcc: evil@x.y` is sent as `Hi Bcc: evil@x.y`, with no `Bcc` header; a 2,000-character subject keeps every line under the 998 bytes RFC 5322 allows.
- The body is `text/plain; charset=utf-8`, quoted-printable; its line breaks are sent as CRLF.
- The message has no `From` header: Gmail must fill it with the account the token belongs to. This is not yet checked against Gmail; the live test below settles it.

Observe it: `TestSendEmailSendsTheMessageBuiltFromItsParameters`, `TestSendEmailPutsASubstitutedSubjectOnOneLine`, `TestSendEmailFoldsALongSubject` and `TestSendEmailRefusesAnInvalidRecipientBeforeCallingGmail` decode the message a fake Gmail received.

## Errors

The step fails, and so does the run, with an error that never holds the token:

| Case | Error |
|---|---|
| the connection is missing or broken | wraps `connections.ErrBlocked`, and Gmail is not called |
| Gmail answers anything but `200` | `gmail answered <status> (<reason>)`, the reason read from Google's error body, `no reason given` without one |
| Gmail answers `200` without an id | `gmail answered 200 without the id of the message` |
| no connection or no complete answer within the limits of the client | `gmail: no complete answer within 15s (HTTP_REQUEST_TIMEOUT)`, or `gmail: no connection within 5s (HTTP_CONNECT_TIMEOUT)` |
| Gmail unreachable (refused, unknown host) | `gmail: ` and the error of the HTTP client |

A `401` or `403` does not mark the connection broken: the next token refresh does, when Google answers `invalid_grant` ([life of a connection](persistence-model.md#life-of-a-connection)).

**No retry, and no idempotency key.** When the user's sending quota is reached, Gmail answers `429` (or `403` for some quotas, [decision 0012](../decisions/0012-poll-gmail-with-a-search-and-a-date-cursor.md)) "Too many requests: User-rate limit exceeded (Mail sending)", which may last hours, and "you can't assume that a 200 response means the email was successfully sent" ([Gmail, handle errors](https://developers.google.com/workspace/gmail/api/guides/handle-errors)). `users.messages.send` accepts no idempotency key, so a timeout or an error answer does not prove the email was not sent: the node asks once, and a retry could send the email twice. This is the open case of [decision 0003](../decisions/0003-store-each-event-once-and-run-each-reaction-once.md).

Observe it: `TestSendEmailFailsOnEveryAnswerButAnId` (one request per case, `429` included), `TestSendEmailKeepsABlockedConnectionVisible`, `TestSendEmailGivesUpAtTheRequestLimitOfTheSharedClient`, `TestSendEmailGivesUpOnABodyThatNeverEnds`, `TestSendEmailAcceptsAnAnswerJustUnderTheLimitAndRefusesOneJustOver`, `TestSendEmailToAnUnreachableGmailFailsWithoutTheToken`.

## Sending to a real inbox

Until a workflow runs end to end, `TestSendEmailToARealInbox` sends one real email. It is skipped unless two variables are set, and has not been run against Gmail yet:

- `GMAIL_LIVE_ACCESS_TOKEN`: an access token with the scope `https://www.googleapis.com/auth/gmail.send`, for example from the [OAuth 2.0 Playground](https://developers.google.com/oauthplayground) (it lasts one hour);
- `GMAIL_LIVE_TO`: the address that receives it.

```bash
cd back
GMAIL_LIVE_ACCESS_TOKEN=<token> GMAIL_LIVE_TO=<address> \
  go test -v -count=1 -run TestSendEmailToARealInbox ./internal/connectors/internal/gmail/
```

Without them it prints `--- SKIP: TestSendEmailToARealInbox` with `GMAIL_LIVE_ACCESS_TOKEN and GMAIL_LIVE_TO are not set`. With them it must log `sent, message_id <id>`, and the email arrives in the inbox of `GMAIL_LIVE_TO` with the subject `AREA live test: café ✓`, from the account of the token.

## What is not done yet

- One recipient only: no list, no `Cc` or `Bcc`.
