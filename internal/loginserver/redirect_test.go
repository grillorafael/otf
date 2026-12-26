package loginserver

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseRedirectURI(t *testing.T) {
	for uri, valid := range map[string]bool{
		// used by terraform and tofu
		"http://localhost:10000/login": true,
		"http://localhost:10010/login": true,
		"https://localhost:10000":      true,
		"http://127.0.0.1:10000/login": true,
		"http://[::1]:10000/login":     true,

		"":                                   false,
		"/login":                             false,
		"//localhost/login":                  false,
		"https://example.com":                false,
		"https://localhost.example.com":      false,
		"https://localhost@example.com":      false,
		"https://user@localhost":             false,
		"https://example.com#localhost":      false,
		"https://example.com/?x=localhost":   false,
		"https://192.168.1.1":                false,
		"javascript://localhost/%0aalert(1)": false,
		"http://local\nhost":                 false,
	} {
		t.Run(uri, func(t *testing.T) {
			_, err := parseRedirectURI(uri)
			assert.Equal(t, valid, err == nil, "%v", err)
		})
	}
}
