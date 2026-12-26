package internal

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Unpack a .tar.gz byte stream to a directory.
//
// The archive is untrusted: nothing is written outside of the directory,
// regardless of whether an entry's path is absolute, contains "..", or traverses
// a symlink that was unpacked earlier. Symlinks themselves are unpacked as-is,
// including those with a target outside of the directory; callers that read
// unpacked files on behalf of a user should therefore do so via os.Root.
func Unpack(r io.Reader, dst string) error {
	gr, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("failed to decompress archive: %w", err)
	}
	tr := tar.NewReader(gr)

	if err := os.MkdirAll(dst, 0o755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return fmt.Errorf("failed to open directory: %w", err)
	}
	defer root.Close()

	// Unpackage contents to the destination directory.
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("failed to untar archive: %w", err)
		}
		if err := unpackEntry(root, header, tr); err != nil {
			return err
		}
	}
	return nil
}

func unpackEntry(root *os.Root, header *tar.Header, contents io.Reader) error {
	// Get rid of absolute paths.
	path := filepath.Clean(strings.TrimLeft(header.Name, "/"))

	// Ensure path's parent directories exist
	if err := root.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// If we have a symlink, just link it.
	if header.Typeflag == tar.TypeSymlink {
		if err := root.Symlink(header.Linkname, path); err != nil {
			return fmt.Errorf("failed creating symlink %q => %q: %w",
				path, header.Linkname, err)
		}
		return nil
	}

	// Only unpack regular files from this point on.
	if header.Typeflag != tar.TypeReg {
		return nil
	}

	// Open a handle to the destination.
	fh, err := root.Create(path)
	if os.IsPermission(err) {
		// This mimics tar's behavior wrt the tar file containing duplicate files
		// and it allowing later ones to clobber earlier ones even if the file
		// has perms that don't allow overwriting.
		_ = root.Chmod(path, 0o600)
		fh, err = root.Create(path)
	}
	if err != nil {
		return fmt.Errorf("failed creating file %q: %w", path, err)
	}

	// Copy the contents.
	_, err = io.Copy(fh, contents)
	if err := errors.Join(err, fh.Close()); err != nil {
		return fmt.Errorf("failed to copy file %q: %w", path, err)
	}

	// Restore the file mode. We have to do this after writing the file,
	// since it is possible we have a read-only mode.
	if err := root.Chmod(path, header.FileInfo().Mode().Perm()); err != nil {
		return fmt.Errorf("failed setting permissions on %q: %w", path, err)
	}
	return nil
}

// Pack a directory into tarball (.tar.gz) and return its contents
func Pack(src string) ([]byte, error) {
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)

	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		target := info.Name()

		if info.Mode()&os.ModeSymlink == os.ModeSymlink {
			target, err = os.Readlink(path)
			if err != nil {
				return nil
			}
		}

		hdr, err := tar.FileInfoHeader(info, target)
		if err != nil {
			return nil
		}
		name, err := filepath.Rel(src, path)
		if err != nil {
			return nil
		}
		hdr.Name = name

		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}

		// Unless it's a normal file there's nothing more to be done
		if hdr.Typeflag != tar.TypeReg {
			return nil
		}

		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()

		_, err = io.Copy(tw, f)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	// Write tar and gzip headers
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
