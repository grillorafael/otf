package decode

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPrecedence ensures path variables cannot be overridden by any other part
// of the request, which is important for signed URLs because only the path is
// signed.
func TestPrecedence(t *testing.T) {
	router := mux.NewRouter()
	router.HandleFunc("/{id}", func(w http.ResponseWriter, r *http.Request) {
		var params struct {
			ID     string `schema:"id"`
			Query  string `schema:"query"`
			Cookie string `schema:"cookie"`
		}
		require.NoError(t, All(&params, r))
		assert.Equal(t, "path", params.ID)
		assert.Equal(t, "query", params.Query)
		assert.Equal(t, "cookie", params.Cookie)

		id, err := Param("id", r)
		require.NoError(t, err)
		assert.Equal(t, "path", id)

		query, err := Param("query", r)
		require.NoError(t, err)
		assert.Equal(t, "query", query)
	})

	r := httptest.NewRequest("POST", "/path?id=query&query=query", strings.NewReader("id=body"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, name := range []string{"id", "query", "cookie"} {
		r.AddCookie(&http.Cookie{Name: name, Value: "cookie"})
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	assert.Equal(t, 200, w.Code)
}
