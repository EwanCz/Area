package gmail

// Scopes are what a user allows the product to do, the narrowest for sending
// an email and for finding new ones with a search: gmail.metadata refuses
// searches.
var Scopes = []string{
	"https://www.googleapis.com/auth/gmail.send",
	"https://www.googleapis.com/auth/gmail.readonly",
}
