package connectors

import "github.com/EwanCz/Area/back/internal/connectors/internal/github"

// What the builder offers for the repository of a GitHub node, named here for
// the API, which cannot import the package of a service.
type (
	// GitHubLister lists the repositories a user reaches through the
	// installations of the GitHub App.
	GitHubLister = github.Lister
	// RepositoryPage is a page of them.
	RepositoryPage = github.RepositoryPage
	// Repository is one of them.
	Repository = github.Repository
)

// GitHubRepositories returns the lister that calls GitHub.
func GitHubRepositories() GitHubLister { return github.NewLister() }
