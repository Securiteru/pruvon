package hosts

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/creack/pty"
)

// SSHRunner executes commands on a remote host via the system `ssh` binary.
// Preferring system ssh keeps Tailscale + agent keys working without reimplementing auth.
type SSHRunner struct {
	user    string
	host    string
	port    int
	keyPath string
	opts    []string
}

// NewSSHRunner builds an SSH-backed command runner for the given host.
func NewSSHRunner(h Host) *SSHRunner {
	port := h.SSHPort
	if port <= 0 {
		port = 22
	}
	user := h.SSHUser
	if user == "" {
		user = "root"
	}
	return &SSHRunner{
		user:    user,
		host:    h.SSHHost,
		port:    port,
		keyPath: h.SSHKeyPath,
		opts:    append([]string(nil), h.SSHOpts...),
	}
}

// RunCommand runs command remotely. For "dokku" and "docker" the binary is
// invoked directly on the remote host; other commands are passed through a shell.
func (r *SSHRunner) RunCommand(command string, args ...string) (string, error) {
	sshArgs := r.baseSSHArgs()
	remote := r.remoteCommand(command, args...)
	sshArgs = append(sshArgs, remote)

	cmd := exec.Command("ssh", sshArgs...)
	var out bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		allOutput := out.String()
		if stderr.Len() > 0 {
			if allOutput != "" {
				allOutput += "\n"
			}
			allOutput += stderr.String()
		}
		return allOutput, wrapSSHRunError(err, stderr.String())
	}
	return out.String(), nil
}

func wrapSSHRunError(err error, stderr string) error {
	stderr = strings.TrimSpace(stderr)
	combined := strings.ToLower(err.Error() + " " + stderr)

	switch {
	case strings.Contains(combined, "permission denied") ||
		strings.Contains(combined, "publickey"):
		return fmt.Errorf(
			"Host unreachable via SSH: permission denied (publickey). Telemetry may still work if telemetry_url is set. (%v - %s)",
			err, stderr,
		)
	case isSSHExit255(err):
		return fmt.Errorf(
			"Host unreachable via SSH: connection failed (exit 255). Telemetry may still work if telemetry_url is set. (%v - %s)",
			err, stderr,
		)
	default:
		return fmt.Errorf("ssh command error: %v - %s", err, stderr)
	}
}

func isSSHExit255(err error) bool {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode() == 255
	}
	return false
}

// StartPTY starts a remote command under a PTY via ssh -t.
func (r *SSHRunner) StartPTY(command string, args ...string) (*os.File, error) {
	sshArgs := r.baseSSHArgs()
	// Force pseudo-tty allocation for interactive sessions.
	sshArgs = append([]string{"-t"}, sshArgs...)
	remote := r.remoteCommand(command, args...)
	sshArgs = append(sshArgs, remote)
	cmd := exec.Command("ssh", sshArgs...)
	return pty.Start(cmd)
}

func (r *SSHRunner) baseSSHArgs() []string {
	args := make([]string, 0, 8+len(r.opts))
	args = append(args,
		"-o", "BatchMode=yes",
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "ConnectTimeout=10",
		"-p", strconv.Itoa(r.port),
	)
	if r.keyPath != "" {
		args = append(args, "-i", r.keyPath)
	}
	args = append(args, r.opts...)
	args = append(args, fmt.Sprintf("%s@%s", r.user, r.host))
	return args
}

func (r *SSHRunner) remoteCommand(command string, args ...string) string {
	return wrapRemoteCommand(command, args...)
}

func wrapRemoteCommand(command string, args ...string) string {
	parts := make([]string, 0, 4+len(args))
	switch command {
	case "docker":
		parts = append(parts, "sudo", "-n", "docker")
	case "dokku":
		parts = append(parts, "sudo", "-n", "-u", "dokku", "dokku")
	default:
		parts = append(parts, shellQuote(command))
	}
	for _, a := range args {
		parts = append(parts, shellQuote(a))
	}
	return strings.Join(parts, " ")
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	if !strings.ContainsAny(s, " \t\n'\"\\$`!*?;&|()<>[]{}") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}
