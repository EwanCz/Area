package envvar

import (
	"fmt"
	"net/url"
	"strings"
)

// CheckAddress checks that address, the value of the variable name, is an
// http or https address with a host, no user and no query or fragment, so the
// server can append its own query to it.
func CheckAddress(name, address string) error {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(address, "?#") {
		return fmt.Errorf("%s is %q: want an http or https address without a query", name, address)
	}
	return nil
}
