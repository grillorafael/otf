package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// TestProtectProcess runs in a child process to avoid altering the process
// running the rest of the tests.
func TestProtectProcess(t *testing.T) {
	if os.Getenv("TEST_PROTECT_PROCESS") == "1" {
		require.NoError(t, ProtectProcess())
		got, err := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0)
		require.NoError(t, err)
		fmt.Printf("dumpable=%d\n", got)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestProtectProcess$")
	cmd.Env = append(os.Environ(), "TEST_PROTECT_PROCESS=1")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	require.Contains(t, string(out), "dumpable=0")
}
