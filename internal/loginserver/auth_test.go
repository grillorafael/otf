package loginserver

import (
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/leg100/otf/internal"
	"github.com/leg100/otf/internal/authz"
	"github.com/leg100/otf/internal/testutils"
	"github.com/leg100/otf/internal/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthHandler_ConsentUI(t *testing.T) {
	srv := fakeServer(t, testutils.NewSecret(t))

	q := "/?"
	q += "redirect_uri=https://localhost:10000"
	q += "&client_id=terraform"
	q += "&response_type=code"

	r := httptest.NewRequest("GET", q, nil)
	w := httptest.NewRecorder()
	srv.authHandler(w, r)
}

func TestAuthHandler_Auth(t *testing.T) {
	secret := testutils.NewSecret(t)
	srv := fakeServer(t, secret)

	q := "/?"
	q += "redirect_uri=https://localhost:10000"
	q += "&client_id=terraform"
	q += "&response_type=code"
	q += "&consented=true"
	q += "&code_challenge_method=S256"
	q += "&state=somethingrandom"

	user := user.NewTestUser(t)
	r := httptest.NewRequest("POST", q, nil)
	r = r.WithContext(authz.AddSubjectToContext(r.Context(), user))
	w := httptest.NewRecorder()
	srv.authHandler(w, r)

	// check redirect URI
	require.Equal(t, 302, w.Code)
	redirect, err := w.Result().Location()
	require.NoError(t, err)
	assert.Equal(t, "localhost:10000", redirect.Host)
	assert.Equal(t, "somethingrandom", redirect.Query().Get("state"))
	// ensure we haven't receive an oauth error payload
	require.Empty(t, redirect.Query().Get("error"))

	// check contents of auth code
	encrypted := redirect.Query().Get("code")
	decrypted, err := internal.Decrypt(encrypted, secret)
	require.NoError(t, err)
	var code authcode
	err = json.Unmarshal(decrypted, &code)
	require.NoError(t, err)
	assert.Equal(t, user.Username, code.Username)
	assert.Equal(t, "https://localhost:10000", code.RedirectURI)
	assert.WithinDuration(t, time.Now().Add(authcodeLifetime), code.ExpiresAt, time.Minute)
}

// TestAuthHandler_UntrustedRedirect ensures neither auth codes nor errors are
// sent to an untrusted URI.
func TestAuthHandler_UntrustedRedirect(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		for _, responseType := range []string{"code", "unsupported"} {
			srv := fakeServer(t, testutils.NewSecret(t))
			q := url.Values{
				"redirect_uri":          {"https://example.com"},
				"client_id":             {ClientID},
				"response_type":         {responseType},
				"consented":             {"true"},
				"code_challenge_method": {"S256"},
			}
			r := httptest.NewRequest(method, "/?"+q.Encode(), nil)
			r = r.WithContext(authz.AddSubjectToContext(r.Context(), user.NewTestUser(t)))
			w := httptest.NewRecorder()
			srv.authHandler(w, r)

			assert.Equal(t, 400, w.Code)
			assert.Empty(t, w.Header().Get("Location"))
		}
	}
}
