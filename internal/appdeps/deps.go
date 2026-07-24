package appdeps

import (
	"github.com/pruvon/pruvon/internal/config"
	"github.com/pruvon/pruvon/internal/dokku"
	"github.com/pruvon/pruvon/internal/exec"
	"github.com/pruvon/pruvon/internal/hosts"
	appsvc "github.com/pruvon/pruvon/internal/services/apps"
)

// Dependencies contains the shared runtime dependencies for handlers.
type Dependencies struct {
	Config       *config.Config
	DokkuRunner  dokku.CommandRunner
	ExecRunner   exec.CommandRunner
	AppService   *appsvc.Service
	HostRegistry *hosts.Registry
}

// NewDependencies constructs the shared handler dependencies.
func NewDependencies(cfg *config.Config) *Dependencies {
	reg, err := hosts.NewRegistry(cfg)
	if err != nil {
		// Fall back to a single local host so the process still starts.
		reg, _ = hosts.NewRegistry(nil)
	}

	dokkuRunner := reg.Runner(reg.Default().ID)
	if dokkuRunner == nil {
		dokkuRunner = dokku.DefaultCommandRunner
	}
	execRunner := exec.NewCommandRunner()

	return &Dependencies{
		Config:       cfg,
		DokkuRunner:  dokkuRunner,
		ExecRunner:   execRunner,
		AppService:   appsvc.NewService(dokkuRunner),
		HostRegistry: reg,
	}
}
