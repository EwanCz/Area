# Gmail: label an email or mark it as read

The REAction `gmail.modify_email` adds an existing label to an email of the user's Gmail account, marks it as read, or both. It is the node `gmail.ModifyEmail` (`back/internal/connectors/internal/gmail/modify.go`), registered in `back/internal/connectors/connectors.go`. Its first use: the trigger `gmail.email_received` ([how it works](gmail-email-received.md)) publishes the `message_id` of the email that started the workflow, this reaction labels it `handled`, and the search of the trigger can exclude `-label:handled`.

Observe it, from `back/`: `go test -v -count=1 -run TestEveryRegisteredNodeKeepsTheContract ./internal/connectors/` prints `--- PASS: TestEveryRegisteredNodeKeepsTheContract/gmail.modify_email`.

## Parameters and keys

| Parameter | Required | What it takes |
|---|---|---|
| `message_id` | yes | the id of the email, usually `{{ trigger.message_id }}` |
| `add_label` | unless `mark_as_read` is true | the name of a label that exists, 225 characters at most |
| `mark_as_read` | no | `true` removes the label `UNREAD`; `false` or left out does nothing |

It publishes `message_id` and `labels`: the ids of the labels of the email after the call (`INBOX,Label_7`), separated by commas, as Gmail answers them.

## What is refused when the workflow is saved

`Validate` makes no network call. It refuses a step that changes nothing (no `add_label` and no `mark_as_read: true`), a label that is blank, longer than 225 characters or holds U+0000, and a `mark_as_read` that is neither `true` nor `false`. A label holding a `{{ }}` reference is checked when the run starts, once resolved.

Observe it: `go test -v -count=1 -run TestModifyEmailValidate ./internal/connectors/internal/gmail/` runs one case per rule, 225 characters passing and 226 refused.

## What the step does

1. If a label is asked, it lists the labels of the mailbox (`GET /labels`) and takes the one whose name matches, case aside: Gmail works with ids, the user writes names.
2. It makes one call, `POST /messages/{id}/modify`, with the label to add and `UNREAD` to remove. The id is escaped in the path, so a value substituted at run time cannot leave it.

The label is looked up **before** the write: a label that does not exist fails the step and the email is not marked as read either. The reaction never creates a label, because that would write in the mailbox beyond what the user asked; the user creates it in Gmail first (a picker will list them, [ARE-175](https://linear.app/area5/issue/ARE-175)).

Observe it: `go test -v -count=1 -run 'TestModifyEmail(LabelsAndMarksAsReadInOneCall|NeverCreatesNorWritesWithAMissingLabel)' ./internal/connectors/internal/gmail/` passes; the second test sends no modify call at all for a missing label.

## Failures

| Case | Result |
|---|---|
| The label does not exist | the step fails, error wrapping `errLabelNotFound`, nothing written |
| Gmail answers 404 for the email: deleted, or an id of another account (Gmail does not tell them apart) | the step fails, error wrapping `errMessageNotFound` |
| An id that is no id (400) or any other answer (503, 429, a timeout) | the step fails with Gmail's status and reason, never taken for a missing email |
| Already labelled, already read | success, Gmail changes nothing: a retried step is harmless |

Observe it: `go test -v -count=1 -run 'TestModifyEmail(OfADeletedMessage|OtherAnswers|Twice)' ./internal/connectors/internal/gmail/`. The error never holds the access token (`TestModifyEmailOfADeletedMessageFailsWithItsCode`).

## The scope, and reconnecting

`messages.modify` needs `gmail.modify`, which `gmail.send` and `gmail.readonly` do not include. The app now asks for `gmail.send` and `gmail.modify` (`gmail.Scopes`): `gmail.modify` includes reading and searching, so `gmail.readonly` is no longer asked, and it never allows deleting an email for good. It is a restricted scope like `gmail.readonly`, see [setting up GitHub and Gmail](setting-up-github-and-gmail.md).

A user connected before this change holds a token without `gmail.modify`: Gmail is expected to refuse the step until they reconnect Gmail (not tried against the real Gmail yet). The services screen does not tell them to yet; it must say so.

## The trial on a real mailbox

Run on 2026-12-21, on one mailbox of a test account, with a token from the OAuth 2.0 Playground holding `gmail.send` and `gmail.modify`. Observe it: `GMAIL_LIVE_ACCESS_TOKEN=<access token> go test -v -count=1 -run TestModifyEmailAgainstARealMailbox ./internal/connectors/internal/gmail/` (the test is skipped without the variable). It sends an email to the mailbox, finds it with the real trigger, creates a label, runs the reaction twice, reads the email back, then deletes the label and puts the email in the trash. It passed, and logged:

- the first run published `labels:Label_2,SENT,INBOX`, and the email held `[Label_2 SENT INBOX]`: the label is added and `UNREAD` is gone (the test checks the email was unread before). The second run published and left the same labels.
- an id of the shape and the range of a real one that does not exist: `gmail answered 404 (notFound)`, wrapped in `errMessageNotFound`. A label that does not exist: `errLabelNotFound`, nothing changed.
- Measured with `curl` on the same mailbox: an id outside the range (`ffffffffffffffff`) and text that is no id (`notanid`) get **400** `invalidArgument`, not 404. The step then fails with `gmail answered 400 (invalidArgument)`, without `errMessageNotFound`: that error means "Gmail says this email does not exist", and a 400 means the id is not one.
- Not tried: a message deleted for good (the scope does not allow deleting one), and an account that has not reconnected after the scope change.

## Not yet

- Deleting, archiving and replying are out of scope.
