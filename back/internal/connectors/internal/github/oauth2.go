package github

import (
	"golang.org/x/oauth2/endpoints"

	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
)

// oauth2Client asks for no scope: a GitHub App has its permissions set at
// GitHub.
var oauth2Client = &provider.OAuth2{Prefix: "GITHUB", Endpoint: endpoints.GitHub}
