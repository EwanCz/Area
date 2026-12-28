package gmail

import (
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/endpoints"

	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
)

// endpoint is Google's, asked for offline access: Google issues a refresh
// token only then, and only at the first consent unless the user is asked for
// it again.
func endpoint() oauth2.Endpoint {
	e := endpoints.Google
	e.AuthURL += "?access_type=offline&prompt=consent"
	return e
}

// oauth2Client asks for what a user allows the product to do: the narrowest
// scopes for sending an email and for finding new ones with a search
// (gmail.metadata refuses searches).
var oauth2Client = &provider.OAuth2{
	Prefix:   "GMAIL",
	Endpoint: endpoint(),
	Scopes: []string{
		"https://www.googleapis.com/auth/gmail.send",
		"https://www.googleapis.com/auth/gmail.readonly",
	},
}
