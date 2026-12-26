package loginserver

import (
	"errors"
	"net"
	"net/url"
)

var errInvalidRedirectURI = errors.New("invalid redirect_uri: must be an http(s) URL with a loopback host")

// parseRedirectURI parses and validates the client's redirect URI.
//
// The only client is the terraform (or tofu) CLI, which starts a temporary web
// server on the user's own machine to receive the auth code:
//
// https://developer.hashicorp.com/terraform/internals/login-protocol
//
// The redirect URI must therefore be a loopback address. Permitting anything
// else would allow a malicious link to send a user's auth code to a third party.
func parseRedirectURI(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errInvalidRedirectURI
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errInvalidRedirectURI
	}
	if u.User != nil || u.Opaque != "" {
		return nil, errInvalidRedirectURI
	}
	if host := u.Hostname(); host != "localhost" {
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			return nil, errInvalidRedirectURI
		}
	}
	return u, nil
}
