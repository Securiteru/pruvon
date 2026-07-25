package hosts

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/pruvon/pruvon/internal/config"
)

func TestNewRegistry_EmptyConfigCreatesLocal(t *testing.T) {
	reg, err := NewRegistry(nil)
	if err != nil {
		t.Fatalf("NewRegistry(nil): %v", err)
	}
	list := reg.List()
	if len(list) != 1 {
		t.Fatalf("expected 1 host, got %d", len(list))
	}
	if list[0].ID != "local" || list[0].Mode != ModeLocal || !list[0].Control {
		t.Fatalf("unexpected default host: %+v", list[0])
	}
	def := reg.Default()
	if def.ID != "local" {
		t.Fatalf("Default() = %q, want local", def.ID)
	}
	if reg.Runner("local") == nil {
		t.Fatal("Runner(local) is nil")
	}
}

func TestNewRegistry_EmptyHostsSliceCreatesLocal(t *testing.T) {
	cfg := &config.Config{Hosts: nil}
	reg, err := NewRegistry(cfg)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if reg.Default().ID != "local" {
		t.Fatalf("expected local default, got %q", reg.Default().ID)
	}
}

func TestNewRegistry_TwoHosts(t *testing.T) {
	enabled := true
	cfg := &config.Config{
		Hosts: []config.HostConfig{
			{
				ID:      "agent-helper",
				Name:    "Agent Helper",
				Mode:    "ssh",
				SSHUser: "azureuser",
				SSHHost: "100.73.253.25",
				SSHPort: 22,
				Enabled: &enabled,
			},
			{
				ID:      "dokku-prod",
				Name:    "Dokku Prod",
				Mode:    "ssh",
				SSHUser: "dokku",
				SSHHost: "100.100.104.101",
				Enabled: &enabled,
			},
		},
	}
	reg, err := NewRegistry(cfg)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	list := reg.List()
	if len(list) != 2 {
		t.Fatalf("expected 2 hosts, got %d", len(list))
	}
	if reg.Default().ID != "agent-helper" {
		t.Fatalf("default = %q, want agent-helper", reg.Default().ID)
	}
	h, ok := reg.Get("dokku-prod")
	if !ok {
		t.Fatal("Get(dokku-prod) missing")
	}
	if h.SSHHost != "100.100.104.101" {
		t.Fatalf("ssh host = %q", h.SSHHost)
	}
	if h.SSHPort != 22 {
		t.Fatalf("ssh port default = %d, want 22", h.SSHPort)
	}
	if reg.Runner("dokku-prod") == nil {
		t.Fatal("Runner(dokku-prod) is nil")
	}
}

func TestNewRegistry_DuplicateID(t *testing.T) {
	cfg := &config.Config{
		Hosts: []config.HostConfig{
			{ID: "a", Mode: "local"},
			{ID: "a", Mode: "local"},
		},
	}
	_, err := NewRegistry(cfg)
	if err == nil {
		t.Fatal("expected duplicate id error")
	}
}

func TestNewRegistry_SSHRequiresHost(t *testing.T) {
	cfg := &config.Config{
		Hosts: []config.HostConfig{
			{ID: "remote", Mode: "ssh"},
		},
	}
	_, err := NewRegistry(cfg)
	if err == nil {
		t.Fatal("expected ssh_host required error")
	}
}

func TestNewRegistry_InvalidMode(t *testing.T) {
	cfg := &config.Config{
		Hosts: []config.HostConfig{
			{ID: "x", Mode: "ftp"},
		},
	}
	_, err := NewRegistry(cfg)
	if err == nil {
		t.Fatal("expected invalid mode error")
	}
}

func TestRegistry_Resolve(t *testing.T) {
	enabled := true
	disabled := false
	cfg := &config.Config{
		Hosts: []config.HostConfig{
			{ID: "a", Name: "A", Mode: "local", Enabled: &enabled},
			{ID: "b", Name: "B", Mode: "local", Enabled: &disabled},
		},
	}
	reg, err := NewRegistry(cfg)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	if reg.Resolve("").ID != "a" {
		t.Fatalf("empty resolve = %q", reg.Resolve("").ID)
	}
	if reg.Resolve("missing").ID != "a" {
		t.Fatalf("missing resolve = %q", reg.Resolve("missing").ID)
	}
	// disabled host falls back to default
	if reg.Resolve("b").ID != "a" {
		t.Fatalf("disabled resolve = %q, want a", reg.Resolve("b").ID)
	}
	if reg.Resolve("a").ID != "a" {
		t.Fatalf("resolve a = %q", reg.Resolve("a").ID)
	}
}

func TestHost_Public(t *testing.T) {
	h := Host{
		ID: "x", Name: "X", Mode: ModeSSH,
		SSHUser: "u", SSHHost: "h", SSHKeyPath: "/secret/key",
		Enabled: true, Control: true,
	}
	p := h.Public()
	if p.ID != "x" || p.Name != "X" || p.Mode != ModeSSH || !p.Enabled || !p.Control {
		t.Fatalf("public view wrong: %+v", p)
	}
}

func TestHost_Public_ControlFalse(t *testing.T) {
	h := Host{
		ID: "agent-helper", Name: "Agent Helper", Mode: ModeSSH,
		Enabled: true, Control: false,
	}
	p := h.Public()
	if p.Control {
		t.Fatalf("expected control=false in public view, got %+v", p)
	}
}

func TestNewRegistry_ControlDefaultsTrue(t *testing.T) {
	cfg := &config.Config{
		Hosts: []config.HostConfig{
			{ID: "a", Mode: "local"},
		},
	}
	reg, err := NewRegistry(cfg)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	h, ok := reg.Get("a")
	if !ok {
		t.Fatal("host a missing")
	}
	if !h.Control {
		t.Fatal("control should default to true when omitted")
	}
	if !h.Public().Control {
		t.Fatal("public view control should default to true")
	}
}

func TestNewRegistry_ControlFalse_RunnerRejects(t *testing.T) {
	control := false
	cfg := &config.Config{
		Hosts: []config.HostConfig{
			{
				ID:      "agent-helper",
				Mode:    "ssh",
				SSHHost: "100.73.253.25",
				Control: &control,
			},
		},
	}
	reg, err := NewRegistry(cfg)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	h, ok := reg.Get("agent-helper")
	if !ok || h.Control {
		t.Fatalf("expected control=false host, got %+v ok=%v", h, ok)
	}
	runner := reg.Runner("agent-helper")
	if runner == nil {
		t.Fatal("Runner is nil")
	}
	_, err = runner.RunCommand("dokku", "apps:list")
	if err == nil {
		t.Fatal("expected telemetry-only runner error")
	}
	want := `host "agent-helper" is telemetry-only (Dokku control disabled)`
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	_, err = runner.StartPTY("dokku", "apps:list")
	if err == nil || err.Error() != want {
		t.Fatalf("StartPTY error = %v, want %q", err, want)
	}
}

func TestShellQuote(t *testing.T) {
	if shellQuote("simple") != "simple" {
		t.Fatalf("simple quote failed: %q", shellQuote("simple"))
	}
	q := shellQuote("has space")
	if q != "'has space'" {
		t.Fatalf("space quote = %q", q)
	}
	q = shellQuote("it's")
	if q != `'it'"'"'s'` {
		t.Fatalf("apostrophe quote = %q", q)
	}
}

func TestWrapRemoteCommand_DockerUsesSudoN(t *testing.T) {
	got := wrapRemoteCommand("docker", "ps", "-a")
	want := "sudo -n docker ps -a"
	if got != want {
		t.Fatalf("wrapRemoteCommand(docker) = %q, want %q", got, want)
	}
}

func TestWrapRemoteCommand_DokkuUsesSudoNUserDokku(t *testing.T) {
	got := wrapRemoteCommand("dokku", "apps:list")
	want := "sudo -n -u dokku dokku apps:list"
	if got != want {
		t.Fatalf("wrapRemoteCommand(dokku) = %q, want %q", got, want)
	}
}

func TestWrapRemoteCommand_OtherCommandsUnchanged(t *testing.T) {
	got := wrapRemoteCommand("uname", "-a")
	want := "uname -a"
	if got != want {
		t.Fatalf("wrapRemoteCommand(uname) = %q, want %q", got, want)
	}
}

func TestWrapRemoteCommand_QuotesArgs(t *testing.T) {
	got := wrapRemoteCommand("docker", "ps", "--format", "{{json .}}")
	want := "sudo -n docker ps --format '{{json .}}'"
	if got != want {
		t.Fatalf("wrapRemoteCommand quoted = %q, want %q", got, want)
	}
}

func TestSSHRunner_RemoteCommandDelegates(t *testing.T) {
	r := NewSSHRunner(Host{SSHUser: "azureuser", SSHHost: "100.100.104.101", SSHPort: 2222})
	got := r.remoteCommand("docker", "stats", "--no-stream")
	want := "sudo -n docker stats --no-stream"
	if got != want {
		t.Fatalf("remoteCommand = %q, want %q", got, want)
	}
}

func TestWrapSSHRunError_PermissionDenied(t *testing.T) {
	err := wrapSSHRunError(errors.New("exit status 255"), "Permission denied (publickey).")
	msg := err.Error()
	if !strings.Contains(msg, "Host unreachable via SSH: permission denied (publickey)") {
		t.Fatalf("message missing host-unreachable hint: %q", msg)
	}
	if !strings.Contains(msg, "telemetry_url") {
		t.Fatalf("message missing telemetry_url hint: %q", msg)
	}
}

func TestWrapSSHRunError_Exit255(t *testing.T) {
	cmd := exec.Command("sh", "-c", "exit 255")
	runErr := cmd.Run()
	if runErr == nil {
		t.Fatal("expected exit 255 from sh")
	}
	err := wrapSSHRunError(runErr, "Connection refused")
	msg := err.Error()
	if !strings.Contains(msg, "Host unreachable via SSH: connection failed (exit 255)") {
		t.Fatalf("expected exit-255 host-unreachable message, got %q", msg)
	}
}

func TestWrapSSHRunError_Generic(t *testing.T) {
	err := wrapSSHRunError(errors.New("exit status 1"), "command not found")
	msg := err.Error()
	if !strings.Contains(msg, "ssh command error") {
		t.Fatalf("expected generic ssh error, got %q", msg)
	}
	if strings.Contains(msg, "Host unreachable via SSH") {
		t.Fatalf("generic error should not claim host unreachable: %q", msg)
	}
}
