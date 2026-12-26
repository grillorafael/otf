package internal

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUnpack(t *testing.T) {
	dst := t.TempDir()

	tarball, err := os.Open("testdata/unpack.tar.gz")
	require.NoError(t, err)

	require.NoError(t, Unpack(tarball, dst))

	var got []string
	filepath.Walk(dst, func(path string, _ os.FileInfo, _ error) error {
		path, err := filepath.Rel(dst, path)
		require.NoError(t, err)
		got = append(got, path)
		return nil
	})
	assert.Equal(t, []string{
		".",
		"dir",
		"dir/file",
		"dir/symlink",
		"file",
	}, got)
}

// TestUnpack_Github tests unpacking a Github archive of a git repository. Their
// archive is somewhat idiosyncratic in that it uses the PAX format, with
// key-values embedded in the tar file. It's tripped up the unpack code before,
// so putting this test in here to prevent a regression.
func TestUnpack_Github(t *testing.T) {
	tarball, err := os.Open("testdata/github.tar.gz")
	require.NoError(t, err)

	require.NoError(t, Unpack(tarball, t.TempDir()))
}

func TestPack(t *testing.T) {
	tarball, err := Pack("testdata/pack")
	require.NoError(t, err)

	// unpack tarball to test its contents
	dst := t.TempDir()
	err = Unpack(bytes.NewReader(tarball), dst)
	require.NoError(t, err)

	assert.FileExists(t, path.Join(dst, "file"))
	assert.DirExists(t, path.Join(dst, "dir"))
	symlink, err := os.Readlink(path.Join(dst, "dir", "symlink"))
	if assert.NoError(t, err) {
		assert.Equal(t, "../file", symlink)
	}
	assert.FileExists(t, path.Join(dst, "dir", "file"))
}

// TestUnpack_Untrusted ensures nothing is written outside of the destination
// directory.
func TestUnpack_Untrusted(t *testing.T) {
	outside := t.TempDir()

	tests := []struct {
		name    string
		entries []tar.Header
		wantErr bool
		// want file at path relative to destination directory
		want string
	}{
		{
			name:    "parent directory",
			entries: []tar.Header{{Name: "../escaped", Typeflag: tar.TypeReg}},
			wantErr: true,
		},
		{
			name:    "nested parent directory",
			entries: []tar.Header{{Name: "a/../../escaped", Typeflag: tar.TypeReg}},
			wantErr: true,
		},
		{
			name: "via absolute symlink",
			entries: []tar.Header{
				{Name: "link", Typeflag: tar.TypeSymlink, Linkname: outside},
				{Name: "link/escaped", Typeflag: tar.TypeReg},
			},
			wantErr: true,
		},
		{
			name: "via relative symlink",
			entries: []tar.Header{
				{Name: "link", Typeflag: tar.TypeSymlink, Linkname: ".."},
				{Name: "link/escaped", Typeflag: tar.TypeReg},
			},
			wantErr: true,
		},
		{
			name: "overwrite target of symlink",
			entries: []tar.Header{
				{Name: "link", Typeflag: tar.TypeSymlink, Linkname: filepath.Join(outside, "escaped")},
				{Name: "link", Typeflag: tar.TypeReg},
			},
			wantErr: true,
		},
		{
			name:    "empty name",
			entries: []tar.Header{{Name: "", Typeflag: tar.TypeReg}},
			wantErr: true,
		},
		{
			name:    "absolute path is made relative",
			entries: []tar.Header{{Name: "/dir/file", Typeflag: tar.TypeReg}},
			want:    "dir/file",
		},
		{
			name: "symlink within directory",
			entries: []tar.Header{
				{Name: "dir/file", Typeflag: tar.TypeReg},
				{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "dir"},
				{Name: "link/another", Typeflag: tar.TypeReg},
			},
			want: "dir/another",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var tarball bytes.Buffer
			gw := gzip.NewWriter(&tarball)
			tw := tar.NewWriter(gw)
			for _, hdr := range tt.entries {
				hdr.Mode = 0o644
				require.NoError(t, tw.WriteHeader(&hdr))
			}
			require.NoError(t, tw.Close())
			require.NoError(t, gw.Close())

			parent := t.TempDir()
			dst := filepath.Join(parent, "dst")

			err := Unpack(&tarball, dst)
			assert.Equal(t, tt.wantErr, err != nil, "%v", err)
			if tt.want != "" {
				assert.FileExists(t, filepath.Join(dst, tt.want))
			}
			assert.NoFileExists(t, filepath.Join(parent, "escaped"))
			assert.NoFileExists(t, filepath.Join(outside, "escaped"))
		})
	}
}
