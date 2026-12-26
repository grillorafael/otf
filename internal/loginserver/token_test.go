package loginserver

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/leg100/otf/internal"
	"github.com/leg100/otf/internal/testutils"
	"github.com/leg100/otf/internal/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTokenHandler(t *testing.T) {
	const (
		redirectURI = "https://localhost:10000/login"
		verifier    = "myverifier"
	)
	hash := sha256.Sum256([]byte(verifier))
	valid := authcode{
		CodeChallenge:       base64.RawURLEncoding.EncodeToString(hash[:]),
		CodeChallengeMethod: "S256",
		Username:            user.MustUsername("bobby"),
		RedirectURI:         redirectURI,
		ExpiresAt:           time.Now().Add(time.Minute),
	}

	tests := []struct {
		name        string
		redirectURI string
		verifier    string
		code        func(authcode) authcode
		wantCode    int
		// want oauth error to be sent to redirect URI
		wantError string
	}{
		{
			name:     "valid",
			wantCode: 200,
		},
		{
			name:      "wrong verifier",
			verifier:  "wrong",
			wantCode:  302,
			wantError: ErrInvalidGrant,
		},
		{
			name: "expired code",
			code: func(c authcode) authcode {
				c.ExpiresAt = time.Now().Add(-time.Second)
				return c
			},
			wantCode:  302,
			wantError: ErrInvalidGrant,
		},
		{
			name:        "different redirect URI",
			redirectURI: "https://localhost:10001/login",
			wantCode:    302,
			wantError:   ErrInvalidGrant,
		},
		{
			name:        "redirect URI is not a loopback address",
			redirectURI: "https://example.com/login",
			wantCode:    400,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			secret := testutils.NewSecret(t)
			srv := fakeServer(t, secret)

			code := valid
			if tt.code != nil {
				code = tt.code(code)
			}
			marshaled, err := json.Marshal(&code)
			require.NoError(t, err)
			encrypted, err := internal.Encrypt(marshaled, secret)
			require.NoError(t, err)

			q := url.Values{
				"redirect_uri":  {cmp.Or(tt.redirectURI, redirectURI)},
				"client_id":     {ClientID},
				"grant_type":    {"authorization_code"},
				"code":          {encrypted},
				"code_verifier": {cmp.Or(tt.verifier, verifier)},
			}
			r := httptest.NewRequest("POST", "/?"+q.Encode(), nil)
			w := httptest.NewRecorder()
			srv.tokenHandler(w, r)

			require.Equal(t, tt.wantCode, w.Code, w.Body.String())
			switch w.Code {
			case 200:
				var response struct {
					AccessToken string `json:"access_token"`
					TokenType   string `json:"token_type"`
				}
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
				assert.Equal(t, "bearer", response.TokenType)
			case 302:
				redirect, err := w.Result().Location()
				require.NoError(t, err)
				assert.Equal(t, tt.wantError, redirect.Query().Get("error"))
			case 400:
				assert.Empty(t, w.Header().Get("Location"))
			}
		})
	}
}
