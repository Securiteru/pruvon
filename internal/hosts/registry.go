package hosts

import (
	"fmt"
	"strings"
	"sync"

	"github.com/pruvon/pruvon/internal/config"
	execpkg "github.com/pruvon/pruvon/internal/exec"
)

// Registry holds configured Dokku hosts and builds per-host runners.
type Registry struct {
	mu       sync.RWMutex
	hosts    map[string]Host
	order    []string
	defaultID string
	runners  map[string]execpkg.CommandRunner
}

// NewRegistry builds a host registry from config.
// When cfg.Hosts is empty/nil, a single implicit local host (id=local) is created.
func NewRegistry(cfg *config.Config) (*Registry, error) {
	r := &Registry{
		hosts:   make(map[string]Host),
		runners: make(map[string]execpkg.CommandRunner),
	}

	var hostCfgs []config.HostConfig
	if cfg != nil {
		hostCfgs = cfg.Hosts
	}

	if len(hostCfgs) == 0 {
		h := Host{
			ID:      "local",
			Name:    "Local",
			Mode:    ModeLocal,
			Enabled: true,
			Control: true,
		}
		r.hosts[h.ID] = h
		r.order = []string{h.ID}
		r.defaultID = h.ID
		r.runners[h.ID] = NewLocalRunner()
		return r, nil
	}

	for i, hc := range hostCfgs {
		h, err := hostFromConfig(hc, i)
		if err != nil {
			return nil, err
		}
		if _, exists := r.hosts[h.ID]; exists {
			return nil, fmt.Errorf("duplicate host id %q", h.ID)
		}
		r.hosts[h.ID] = h
		r.order = append(r.order, h.ID)
		r.runners[h.ID] = runnerFor(h)
		if r.defaultID == "" && h.Enabled {
			r.defaultID = h.ID
		}
	}

	if r.defaultID == "" && len(r.order) > 0 {
		r.defaultID = r.order[0]
	}
	return r, nil
}

func hostFromConfig(hc config.HostConfig, index int) (Host, error) {
	id := strings.TrimSpace(hc.ID)
	if id == "" {
		return Host{}, fmt.Errorf("hosts[%d]: id is required", index)
	}
	name := strings.TrimSpace(hc.Name)
	if name == "" {
		name = id
	}

	mode := Mode(strings.ToLower(strings.TrimSpace(hc.Mode)))
	if mode == "" {
		mode = ModeLocal
	}
	if mode != ModeLocal && mode != ModeSSH {
		return Host{}, fmt.Errorf("hosts[%d] %q: invalid mode %q (want local|ssh)", index, id, hc.Mode)
	}

	enabled := true
	if hc.Enabled != nil {
		enabled = *hc.Enabled
	}
	control := true
	if hc.Control != nil {
		control = *hc.Control
	}

	h := Host{
		ID:           id,
		Name:         name,
		Mode:         mode,
		SSHUser:      strings.TrimSpace(hc.SSHUser),
		SSHHost:      strings.TrimSpace(hc.SSHHost),
		SSHPort:      hc.SSHPort,
		SSHKeyPath:   strings.TrimSpace(hc.SSHKeyPath),
		SSHOpts:      append([]string(nil), hc.SSHOpts...),
		TelemetryURL: strings.TrimSpace(hc.TelemetryURL),
		Enabled:      enabled,
		Control:      control,
	}

	if h.Mode == ModeSSH {
		if h.SSHHost == "" {
			return Host{}, fmt.Errorf("hosts[%d] %q: ssh_host is required for mode=ssh", index, id)
		}
		if h.SSHPort <= 0 {
			h.SSHPort = 22
		}
		if h.SSHUser == "" {
			h.SSHUser = "root"
		}
	}

	return h, nil
}

func runnerFor(h Host) execpkg.CommandRunner {
	if !h.Control {
		return newNoControlRunner(h.ID)
	}
	switch h.Mode {
	case ModeSSH:
		return NewSSHRunner(h)
	default:
		return NewLocalRunner()
	}
}

// Get returns a host by ID.
func (r *Registry) Get(id string) (Host, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	h, ok := r.hosts[id]
	return h, ok
}

// List returns hosts in config order.
func (r *Registry) List() []Host {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Host, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.hosts[id])
	}
	return out
}

// Default returns the default (first enabled) host.
func (r *Registry) Default() Host {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if h, ok := r.hosts[r.defaultID]; ok {
		return h
	}
	if len(r.order) > 0 {
		return r.hosts[r.order[0]]
	}
	return Host{ID: "local", Name: "Local", Mode: ModeLocal, Enabled: true, Control: true}
}

// DefaultID returns the default host id.
func (r *Registry) DefaultID() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.defaultID
}

// Runner returns the CommandRunner for a host id.
// Falls back to the default host runner when id is unknown.
func (r *Registry) Runner(id string) execpkg.CommandRunner {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if runner, ok := r.runners[id]; ok {
		return runner
	}
	if runner, ok := r.runners[r.defaultID]; ok {
		return runner
	}
	return NewLocalRunner()
}

// Resolve picks a host by id, falling back to default when empty/unknown.
func (r *Registry) Resolve(id string) Host {
	id = strings.TrimSpace(id)
	if id != "" {
		if h, ok := r.Get(id); ok && h.Enabled {
			return h
		}
	}
	return r.Default()
}
