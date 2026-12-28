package provider

// Env reads the configuration of the server: the getenv function the code
// injects (os.Getenv outside tests), so that a test sets its own variables.
// Calling it, env("NAME"), reads one variable; the methods read the variables
// that follow a naming rule, so that the rule is written once.
type Env func(name string) string

// App returns the client id and the client secret of the application the
// product registered at a service, read from <prefix>_CLIENT_ID and
// <prefix>_CLIENT_SECRET (prefix is "GITHUB" for GITHUB_CLIENT_ID), and whether
// both are set. A service whose application is not configured has none: ok is
// false, and so is it for an empty prefix, which names no application. The
// secret is returned to the caller and appears in no error.
func (e Env) App(prefix string) (id, secret string, ok bool) {
	if prefix == "" {
		return "", "", false
	}
	id, secret = e(prefix+"_CLIENT_ID"), e(prefix+"_CLIENT_SECRET")
	return id, secret, id != "" && secret != ""
}
