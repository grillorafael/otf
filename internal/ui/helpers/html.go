package helpers

import (
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gomarkdown/markdown"
	"github.com/leg100/otf/internal/path"
	"github.com/microcosm-cc/bluemonday"
)

const (
	pathCookie = "path"
)

// markdownPolicy permits the formatting typically found in user generated
// content whilst removing anything that could execute a script.
var markdownPolicy = bluemonday.UGCPolicy()

// MarkdownToHTML converts markdown to HTML. The markdown is untrusted, and both
// it and any HTML embedded within it are sanitized.
func MarkdownToHTML(md []byte) template.HTML {
	return template.HTML(markdownPolicy.SanitizeBytes(markdown.ToHTML(md, nil, nil)))
}

// htmlPanic raises a panic - an upstream middleware handler should catch the panic
// and sends an HTTP500 to the user.
func htmlPanic(format string, a ...any) {
	panic(fmt.Sprintf(format, a...))
}

// SendUserToLoginPage sends user to the login prompt page, saving the original
// path they tried to access so it can return them there after login.
func SendUserToLoginPage(w http.ResponseWriter, r *http.Request) {
	// if request path was for a background event-stream then save the referring
	// html page, otherwise the user will be returned to a blank page.
	returnURL := r.URL.String()
	if r.Header.Get("Accept") == "text/event-stream" {
		returnURL = localURL(r.Referer())
	}
	SetCookie(w, pathCookie, returnURL, nil)

	// Force ajax requests to reload entire page
	if isHTMX := r.Header.Get("HX-Request"); isHTMX == "true" {
		w.Header().Add("HX-Refresh", "true")
		return
	}
	http.Redirect(w, r, path.Login(), http.StatusFound)
}

// localURL strips the scheme and host from a URL, ensuring it can only be used to
// redirect a user to a page on this site. If it is not the URL of a UI page then
// the URL of the user's profile page is returned instead.
func localURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || !strings.HasPrefix(u.Path, path.Prefix+"/") {
		return path.Profile()
	}
	return u.RequestURI()
}

// ReturnUserOriginalPage returns a user to the original page they tried to
// access before they were redirected to the login page.
func ReturnUserOriginalPage(w http.ResponseWriter, r *http.Request) {
	// Return user to the original path they attempted to access
	if cookie, err := r.Cookie(pathCookie); err == nil {
		SetCookie(w, pathCookie, "", &time.Time{})
		http.Redirect(w, r, cookie.Value, http.StatusFound)
	} else {
		http.Redirect(w, r, path.Profile(), http.StatusFound)
	}
}
