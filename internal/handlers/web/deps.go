package web

import (
	"github.com/pruvon/pruvon/internal/appdeps"
	"github.com/pruvon/pruvon/internal/dokku"
	"github.com/pruvon/pruvon/internal/hosts"

	"github.com/gofiber/fiber/v2"
)

var dokkuRunner dokku.CommandRunner = dokku.DefaultCommandRunner

var hostRegistry *hosts.Registry

// InitializeDependencies configures shared dependencies for web handlers.
func InitializeDependencies(deps *appdeps.Dependencies) {
	if deps == nil {
		return
	}
	if deps.DokkuRunner != nil {
		dokkuRunner = deps.DokkuRunner
	}
	if deps.HostRegistry != nil {
		hostRegistry = deps.HostRegistry
	}
}

// Runner returns the request-scoped Dokku command runner, falling back to the package default.
func Runner(c *fiber.Ctx) dokku.CommandRunner {
	if c != nil {
		if r, ok := hosts.RunnerFromCtx(c); ok && r != nil {
			return r
		}
	}
	return dokkuRunner
}
