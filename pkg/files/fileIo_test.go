package files

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCreateFileWithContent(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "work")
	require.NoError(t, os.MkdirAll(filepath.Join(work, "sub"), 0700))
	t.Chdir(work)

	// relative, parent-relative and absolute paths all keep working; overwrite truncates
	for _, name := range []string{"sub/a.json", "../b.json", filepath.Join(base, "c.json")} {
		require.NoError(t, CreateFileWithContent(name, "long old content"), name)
		require.NoError(t, CreateFileWithContent(name, "new"), name)
		got, err := os.ReadFile(filepath.Join(work, name))
		if filepath.IsAbs(name) {
			got, err = os.ReadFile(name)
		}
		require.NoError(t, err)
		require.Equal(t, "new", string(got), name)
	}

	// a symlink at the target must not redirect the write
	outside := filepath.Join(base, "outside.json")
	require.NoError(t, os.WriteFile(outside, []byte("keep"), 0600))
	require.NoError(t, os.Symlink(outside, filepath.Join(work, "link.json")))
	require.Error(t, CreateFileWithContent("link.json", "pwned"))
	got, err := os.ReadFile(outside)
	require.NoError(t, err)
	require.Equal(t, "keep", string(got))

	// directories are refused
	require.Error(t, CreateFileWithContent("sub", "x"))
}
