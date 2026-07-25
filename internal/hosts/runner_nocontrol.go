package hosts

import (
	"fmt"
	"os"

	execpkg "github.com/pruvon/pruvon/internal/exec"
)

// noControlRunner rejects Dokku/docker control ops for telemetry-only hosts.
type noControlRunner struct {
	hostID string
}

func newNoControlRunner(hostID string) execpkg.CommandRunner {
	return &noControlRunner{hostID: hostID}
}

func (r *noControlRunner) err() error {
	return fmt.Errorf("host %q is telemetry-only (Dokku control disabled)", r.hostID)
}

func (r *noControlRunner) RunCommand(command string, args ...string) (string, error) {
	return "", r.err()
}

func (r *noControlRunner) StartPTY(command string, args ...string) (*os.File, error) {
	return nil, r.err()
}
