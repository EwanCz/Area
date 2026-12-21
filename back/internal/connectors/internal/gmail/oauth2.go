package gmail

// Scopes are what a user allows the product to do: send an email, and read,
// search, label and mark as read the emails of the mailbox. gmail.modify
// includes reading and searching, which gmail.metadata refuses; it is the
// narrowest scope that lets messages.modify change the labels of an email, and
// it never allows deleting one for good.
var Scopes = []string{
	"https://www.googleapis.com/auth/gmail.send",
	"https://www.googleapis.com/auth/gmail.modify",
}
