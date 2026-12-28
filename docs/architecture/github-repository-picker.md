# Picking a GitHub repository

The builder offers the repositories of the connected user for the parameter `repository` of the GitHub nodes (the triggers [a pull request is opened](github-webhooks.md#the-trigger-of-an-opened-pull-request) and [an issue is opened](github-issue-opened.md), the reactions [comment on a pull request](github-comment-pull-request.md) and [create an issue](github-create-issue.md)), so the user does not have to type `owner/name`. The server declares which parameters get it, in [`GET /api/about.json`](#which-parameters-get-it), so the client names no service. The list comes from one route, `GET /api/connections/github/repositories`, which reads GitHub with the user's own connection.

## The route

| Request | Answer | Code |
|---|---|---|
| `GET /api/connections/github/repositories?limit=100&offset=0` | `200`, `{"items":[{"fullName":"octo-org/hello","repositoryId":71,"installationId":7}],"total":130}` | |
| `limit` outside 1 to 100, or `offset` below 0 | `400`, GitHub is not called | `request.invalid_parameter` |
| no session | `401` | `auth.session_required` |
| no GitHub connection, or a broken one | `409`, GitHub is not called | `connection.required` |
| GitHub refuses the token | `409`, and the connection is marked **Not working** | `connection.required` |
| any other failure of GitHub, or more than 20 s (`listBudget`) | `502`, logged, nothing else changes | `service.unavailable` |

Without `limit` the page holds 20 repositories, as every list of the API does; the builder asks for 100, the most the server answers. The caller is the session's user: the route takes no user id, and reads only the connection of that user. [`openapi.yaml`](../../back/openapi.yaml) is the contract (`listGithubRepositories`).

## What it reads at GitHub

The installations of the GitHub App the user reaches (`GET /user/installations`, the first 100), then the repositories of each (`GET /user/installations/{id}/repositories`), in the order GitHub gives them: the same two listings as [what an enabled workflow watches](github-webhooks.md#what-an-enabled-workflow-watches), read by `github.Lister` (`back/internal/connectors/internal/github/repositories.go`) with the same client and the same `APIError`.

GitHub pages by number and this API by offset, so `Lister` maps the window `[offset, offset + limit)` on GitHub's pages of 100: one call for the installations, then for each installation one call (two when the window straddles two of GitHub's pages) for the page that holds the start of the window, or, for an installation after the window, one call of one item, which gives its `total_count`. `total` is the sum of the counts of all installations. At most 1 + 100 + 1 calls (102), never retried. Each page is read by `repositoriesPage` (`back/internal/connectors/internal/github/api.go`), the function through which `Watch` and `Recheck` read the same listing: it returns a `404` as the `*APIError` it is, and `Lister` counts it as an installation with no repository (removed since it was listed).

- **An account with no installation, or an installation with no repository**, answers `200` with `"items":[]` and `"total":0`, never `null`. The builder then says to install the GitHub App on the repositories to use.
- **More than 100 installations**: only the first 100 are read, and `total` counts only theirs. The user can still type the repository.
- **An installation removed between the two listings** counts for no repository.
- **A past-the-end `offset`** answers an empty page with the real `total`.

## A token GitHub refuses

An access token the user revoked at GitHub is refused (`401`) before it expires, so no refresh ever notices it. The route then calls `Tokens.Refused` (`back/internal/connections/tokens.go`), which locks the connection and marks it broken with the reason `connection.token_refused`, only if the stored access token is still the refused one: a user who connected again meanwhile keeps the new connection. The services page and the builder then show it **Not working** with its **Reconnect** button, and the route answers `409` without calling GitHub until the user connects again. Only a `401` does this: a `403` or a `429` (a missing permission, the rate limit) and a failure of GitHub answer `502` and break nothing.

## Which parameters get it

`GET /api/about.json` gives a parameter the optional member `picker` when the builder can help to fill it. Today its only value is `github.repositories`, set on the parameter `repository` of `github.pull_request_opened`, `github.issue_opened`, `github.comment_pull_request` and `github.create_issue`; every other parameter has no `picker` member at all. The four nodes take their `repository` from one declaration (`repositoryParam`, `back/internal/connectors/internal/github/repository.go`), so a GitHub node added later that takes it gets the picker without a line of its own. `node.Param.Picker` is only a help: the server accepts the same values with or without it, `owner/name` typed by hand included, and `node.Check` refuses a picker on a parameter that is not a string.

The web client keeps a map from each identifier it knows to the control it draws (`pickers`, `front/web/src/workflows/builder/pickers.tsx`), and reads nothing else: not the name of the parameter, not the id of the service. A `picker` it does not know, which a newer server may send, shows a plain text field. The control reads with the user's connection to the service of the node, so it is offered only while that connection works.

## In the builder

Under a parameter declared with `picker: github.repositories`, next to **Insert a value**, the button **Pick a repository** opens a menu, only while GitHub is connected. The field stays a text field: the user can type `owner/name` whether the list loads, fails or is empty, and picking an item writes its `owner/name` over what the field held.

- The list is asked for when the menu opens, 100 repositories at a time; **Show more** at its end asks for the next page while the menu stays open, until the label **Your repositories (250 of 250)** says all are read.
- While it loads, the menu says so; when it fails, it says so and offers **Try again**; when the account reaches no repository, it tells to install the GitHub App of the server on the repositories to use, then to open the list again.
- A `409` makes the builder read the connections again, so the panel shows GitHub as **Not working** with **Reconnect GitHub**, the button goes, and the focus goes back to the field.
- The menu is a menu of the same kind as **Insert a value**: Tab to the button, Enter, arrow keys, `End` for the last item, Enter to choose, Escape to close with the focus back on the button; a choice puts the focus in the field. Texts in English and French.

## Observe it

From `back/`, with a PostgreSQL reachable at `TEST_DATABASE_URL` for the second command. The GitHub of these tests is a fake that pages like GitHub (`per_page`, `page`, `total_count`) and answers only to the token of the user.

- `go test -v -run 'TestListPagesTheRepositoriesOfOneInstallation|TestListReadsOnlyThePagesOfTheWindow|TestListReadsTheFirstHundred' ./internal/connectors/internal/github/` passes 14 cases of the window: 3 repositories, exactly 100, 101 (first page, then the last), 250 (first, second, last page), a window over two pages of GitHub, the last repository, an offset equal to the total and past it, a page of 1; the installation before the window read with a page past its end, the one after it with `per_page=1`; and 101 installations read as 100 (101 calls).
- `go test -v -run 'TestListOf|TestListContinues|TestListSkips' ./internal/connectors/internal/github/` passes zero installation, an installation without repository (empty, not `nil`) and a window across installations.
- `go test -v -run 'TestRepositoriesPage' ./internal/connectors/internal/github/` passes the seven tests of the shared page function: a page of 100 out of 250 with its total and the request it makes, the first page, the last short page, a page past the end and one item per page, an installation without repository, an answer without its list, the `*APIError` of a `404`, `401` and `502`, no token in any error, and no call without a token.
- `go test -v -run 'TestListSays|TestLookups' ./internal/connectors/internal/github/` passes a `401` (also on the second listing) wrapping `node.ErrTokenRefused`, and a `403`, `429` and `502` that do not; `TestLookups…` run the same errors, the missing token and the 50 ms limit of the shared client through `List`, as through `Watch` and `Recheck`.
- `go test -v -run 'TestTheRepositoriesAre|TestAPageIs|TestAnAccountWithoutRepository|TestAPageOutOfItsRange|TestWithoutASession|TestAUserWithoutAWorkingConnectionToGitHub|TestATokenGitHub|TestAFailureOfGitHub|TestAListingOver' ./cmd/api/internal/routes/connections/` passes the route: the page and its ids, the defaults 20 and 0, `"items":[]`, `limit` 0, 101 and -1 and `offset` -1 answering `400` before any call, `401`, `409` for a missing, another user's, another service's and a broken connection with no call to GitHub, a refused token answering `409` and listed as `broken` with `connection.token_refused`, `502` with no detail of GitHub's answer and the connection still `connected`, and a listing over its budget.
- `go test -v -run 'Refused' ./internal/connections/` passes the three cases of `Tokens.Refused`: it marks the connection, it marks nothing when the stored token is not the refused one, and a missing or already broken connection is no error and keeps its first reason.
- `go test -run 'TestContract' ./cmd/api/internal/` checks each of the six answers of the route against `openapi.yaml`.
- `go test -v -run 'TestOnlyTheRepositoryOfTheGitHubNodesHasAPicker|TestGenerateServices|TestGetAbout' ./cmd/api/internal/routes/about/` passes the document: `github.pull_request_opened`, `github.issue_opened`, `github.comment_pull_request` and `github.create_issue` carry `"picker":"github.repositories"` on `repository` and no other parameter of any node carries one, the member is absent, never empty, and its value is one the contract lists. Served in-process from the handler, the parameter reads `{"description": "The repository, as owner/name.", "name": "repository", "picker": "github.repositories", "required": true, "secret": false, "type": "string"}`.
- `go test -v -run 'TestCheckAcceptsAPickerOnAStringAndStaysFreeText|TestCheckRefusesEachBrokenRule' ./internal/node/` passes a picker on a string that still accepts a value the list does not hold, and a picker on a number refused (`parameter "to" has the picker "github.repositories" but is of type "number"`).
- From `front/web/`, `npx vitest run src/workflows/builder/RepositoryPicker.test.tsx` passes 23 tests: a choice with the keyboard and with the mouse; typing while the list loads and after it failed; **Try again**; the `409` showing **Reconnect GitHub**; the hint for an account with no repository; 100 of 100 (no **Show more**), 100 of 101 and 100 of 250 read page after page with the keyboard and with the mouse; a failing second page keeping the first; the reaction as well as the trigger; no button for a parameter without a `picker`, for a parameter named `repository` whose declaration holds none, nor for the identifiers `gitlab.projects`, `constructor`, `github.repositories ` (a trailing space) and the empty string, where the field stays a text field; the button for a parameter of another name that the server declares one for; no button while GitHub is not connected or broken; French.

Not yet tried against a real GitHub App: the answers of GitHub in these tests follow its documentation, among them that a page past the end of `/user/installations/{id}/repositories` answers an empty list with its `total_count`. To try it, connect GitHub as in [setting up GitHub and Gmail](setting-up-github-and-gmail.md), install the App on a repository, and open **Pick a repository** in the builder: the repository must be listed; with the App installed on none, the menu must say to install it.
