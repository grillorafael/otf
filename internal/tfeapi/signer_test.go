package tfeapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/leg100/otf/internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeHandlers struct{}

func (fakeHandlers) AddHandlers(r *mux.Router) {
	r.HandleFunc("/upload/{id}", RequireSignedURL(func(http.ResponseWriter, *http.Request) {}))
}

func TestRequireSignedURL(t *testing.T) {
	signer := NewSigner([]byte("abcdef123"))
	router := mux.NewRouter()
	(&Handlers{
		Handlers: []internal.Handlers{fakeHandlers{}},
		Verifier: signer,
	}).AddHandlers(router)

	signed, err := signer.Sign("/upload/123", time.Now().Add(time.Minute))
	require.NoError(t, err)
	expired, err := signer.Sign("/upload/123", time.Now().Add(-time.Minute))
	require.NoError(t, err)

	for name, tt := range map[string]struct {
		path string
		want int
	}{
		"signed":   {signed, 200},
		"expired":  {expired, 401},
		"tampered": {signed + "4", 401},
		"unsigned": {"/api/v2/upload/123", 401},
	} {
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("PUT", tt.path, nil))
			assert.Equal(t, tt.want, w.Code)
		})
	}
}
