package hosts

// Mode identifies how Pruvon reaches a Dokku host.
type Mode string

const (
	ModeLocal Mode = "local"
	ModeSSH   Mode = "ssh"
)

// Host describes a Dokku control target.
// TelemetryURL is an optional cmdcenter-style HTTP endpoint for remote metrics.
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
}

// PublicView is the safe JSON shape returned by the hosts API.
type PublicView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Mode    Mode   `json:"mode"`
	Enabled bool   `json:"enabled"`
}

// Public returns a secret-free view of the host.
func (h Host) Public() PublicView {
	return PublicView{
		ID:      h.ID,
		Name:    h.Name,
		Mode:    h.Mode,
		Enabled: h.Enabled,
	}
}
