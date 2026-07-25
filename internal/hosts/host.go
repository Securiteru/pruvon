package hosts

// Mode identifies how Pruvon reaches a Dokku host.
type Mode string

const (
	ModeLocal Mode = "local"
	ModeSSH   Mode = "ssh"
)

// Host describes a Dokku control target.
// TelemetryURL is an optional cmdcenter-style HTTP endpoint for remote metrics.
// Control is true when Dokku/docker commands may run; false means telemetry-only.
type Host struct {
	ID           string
	Name         string
	Mode         Mode
	SSHUser      string
	SSHHost      string
	SSHPort      int
	SSHKeyPath   string
	SSHOpts      []string
	TelemetryURL string
	Enabled      bool
	Control      bool
}

// PublicView is the safe JSON shape returned by the hosts API.
type PublicView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Mode    Mode   `json:"mode"`
	Enabled bool   `json:"enabled"`
	Control bool   `json:"control"`
}

// Public returns a secret-free view of the host.
func (h Host) Public() PublicView {
	return PublicView{
		ID:      h.ID,
		Name:    h.Name,
		Mode:    h.Mode,
		Enabled: h.Enabled,
		Control: h.Control,
	}
}
