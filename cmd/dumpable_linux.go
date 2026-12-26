package cmd

import (
	"golang.org/x/sys/unix"
)

// ProtectProcess prevents other processes running as the same user from reading
// this process's memory and environment variables, e.g. via /proc/<pid>/environ.
//
// By default runs are executed as child processes of otfd and otf-agent, under
// the same user. This prevents the code in a run from reading the secrets of its
// parent. It is not a substitute for proper isolation: it has no effect on
// processes with the CAP_SYS_PTRACE capability, nor does it hide secrets passed
// as command line arguments or files.
func ProtectProcess() error {
	return unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0)
}
