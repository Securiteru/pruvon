package hosts

import (
	"os"

	execpkg "github.com/pruvon/pruvon/internal/exec"
)

// LocalRunner wraps the existing local sudo-dokku command runner.
// Behavior matches exec.RealCommandRunner (sudo -n -u dokku dokku ...).
type LocalRunner struct {
	inner execpkg.CommandRunner
}

// NewLocalRunner returns a runner that executes commands on the local host.
func NewLocalRunner() *LocalRunner {
	return &LocalRunner{inner: execpkg.NewCommandRunner()}
}

// NewLocalRunnerWith wraps an existing CommandRunner (useful in tests).
func NewLocalRunnerWith(inner execpkg.CommandRunner) *LocalRunner {
	if inner == nil {
		inner = execpkg.NewCommandRunner()
	}
	return &LocalRunner{inner: inner}
}

// RunCommand executes a command on the local host.
func (r *LocalRunner) RunCommand(command string, args ...string) (string, error) {
	return r.inner.RunCommand(command, args...)
}

// StartPTY starts a PTY-backed command on the local host.
func (r *LocalRunner) StartPTY(command string, args ...string) (*os.File, error) {
	return r.inner.StartPTY(command, args...)
}
