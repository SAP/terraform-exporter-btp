//go:build unix

package files

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCreateFileWithContentRefusesFIFO(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "pipe.json")
	require.NoError(t, syscall.Mkfifo(fifo, 0600))

	done := make(chan error, 1)
	go func() { done <- CreateFileWithContent(fifo, "x") }()
	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("CreateFileWithContent blocked on a FIFO")
	}
}
