package helpers

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMarkdownToHTML(t *testing.T) {
	t.Run("retains formatting", func(t *testing.T) {
		got := string(MarkdownToHTML([]byte("# Title\n\n[link](https://example.com)\n\n|a|b|\n|-|-|\n|1|2|\n\n```hcl\nfoo {}\n```\n")))
		assert.Contains(t, got, "<h1>Title</h1>")
		assert.Contains(t, got, `<a href="https://example.com"`)
		assert.Contains(t, got, "<td>1</td>")
		assert.Contains(t, got, "<code")
	})
	t.Run("removes scripts", func(t *testing.T) {
		got := string(MarkdownToHTML([]byte("<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>\n\n[link](javascript:alert(1))\n")))
		assert.NotContains(t, got, "<script")
		assert.NotContains(t, got, "onerror")
		assert.NotContains(t, got, "javascript:")
	})
}

func TestLocalURL(t *testing.T) {
	for raw, want := range map[string]string{
		"https://otf.example.com/app/runs/run-123?page=2": "/app/runs/run-123?page=2",
		"https://evil.example.com//evil.example.com/app/": "/app/profile",
		"https://evil.example.com/":                       "/app/profile",
		"":                                                "/app/profile",
	} {
		assert.Equal(t, want, localURL(raw), raw)
	}
}

func TestRenderFlashes(t *testing.T) {
	var got bytes.Buffer
	err := renderFlashes([]Flash{
		{Type: FlashErrorType, Message: "<script>alert(1)</script>"},
		{Type: FlashSuccessType, Message: "with link", Link: &FlashLink{Text: "click", URL: "https://example.com"}},
		{Type: FlashSuccessType, Message: "with bad link", Link: &FlashLink{Text: "click", URL: "javascript:alert(1)"}},
		{Type: FlashSuccessType, Message: "with token", Token: "my-token"},
	}).Render(context.Background(), &got)
	require.NoError(t, err)

	assert.NotContains(t, got.String(), "<script>")
	assert.Contains(t, got.String(), "&lt;script&gt;")
	assert.Contains(t, got.String(), `href="https://example.com"`)
	assert.NotContains(t, got.String(), "javascript:")
	assert.Contains(t, got.String(), "my-token")
}
