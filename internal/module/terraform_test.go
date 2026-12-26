package module

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/leg100/otf/internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnmarshalTerraformModule(t *testing.T) {
	// create temporary directories within a known directory in order to check
	// they're cleaned up.
	tmpdir := t.TempDir()
	t.Setenv("TMPDIR", tmpdir)

	src := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(src, "main.tf"), []byte(`variable "foo" {}`), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(src, "README.md"), []byte("# hello"), 0o644))
	tarball, err := internal.Pack(src)
	require.NoError(t, err)

	got, err := UnmarshalTerraformModule(tarball)
	require.NoError(t, err)
	assert.Contains(t, got.Variables, "foo")
	assert.Equal(t, "# hello", string(got.GetReadme()))

	entries, err := os.ReadDir(tmpdir)
	require.NoError(t, err)
	assert.Empty(t, entries, "temporary directory has not been removed")
}

// TestUnmarshalTerraformModule_Symlinks ensures a module cannot use symlinks to
// read files from elsewhere on the server.
func TestUnmarshalTerraformModule_Symlinks(t *testing.T) {
	outside := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(outside, "secret.tf"), []byte(`variable "secret" {}`), 0o644))

	t.Run("readme", func(t *testing.T) {
		src := t.TempDir()
		require.NoError(t, os.Symlink(filepath.Join(outside, "secret"), filepath.Join(src, "README.md")))
		tarball, err := internal.Pack(src)
		require.NoError(t, err)

		got, err := UnmarshalTerraformModule(tarball)
		require.NoError(t, err)
		assert.Empty(t, got.GetReadme())
	})

	t.Run("config", func(t *testing.T) {
		src := t.TempDir()
		require.NoError(t, os.Symlink(filepath.Join(outside, "secret.tf"), filepath.Join(src, "main.tf")))
		tarball, err := internal.Pack(src)
		require.NoError(t, err)

		got, err := UnmarshalTerraformModule(tarball)
		if err == nil {
			assert.NotContains(t, got.Variables, "secret")
		}
	})
}
