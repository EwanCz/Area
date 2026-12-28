package discord

import (
	"golang.org/x/oauth2"

	"github.com/EwanCz/Area/back/internal/connectors/internal/provider"
)

// Endpoints of Discord's OAuth2: the page where the user picks a server and a
// channel, and the exchange of the code and of the refresh token.
const (
	authURL  = "https://discord.com/oauth2/authorize"
	tokenURL = "https://discord.com/api/oauth2/token"
)

// oauth2Client asks for a webhook in a channel the user chooses at Discord,
// which every post of the product goes through, and which Discord answers the
// exchange of the code with.
var oauth2Client = &provider.OAuth2{
	Prefix:   "DISCORD",
	Endpoint: oauth2.Endpoint{AuthURL: authURL, TokenURL: tokenURL},
	Scopes:   []string{"webhook.incoming"},
}
