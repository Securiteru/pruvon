package api

import (
	"fmt"

	"github.com/pruvon/pruvon/internal/appdeps"
	"github.com/pruvon/pruvon/internal/dokku"
	"github.com/pruvon/pruvon/internal/hosts"
	appsvc "github.com/pruvon/pruvon/internal/services/apps"

	"github.com/gofiber/fiber/v2"
)

var commandRunner dokku.CommandRunner = dokku.DefaultCommandRunner

var appService = appsvc.NewService(commandRunner)

var hostRegistry *hosts.Registry

func initializeDependencies(deps *appdeps.Dependencies) {
	if deps == nil {
		return
	}
	if deps.DokkuRunner != nil {
		commandRunner = deps.DokkuRunner
	}
	if deps.AppService != nil {
		appService = deps.AppService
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
	return commandRunner
}

// AppService returns a Service bound to the request-scoped runner.
func AppService(c *fiber.Ctx) *appsvc.Service {
	return appsvc.NewService(Runner(c))
}

// HostRegistry returns the shared host registry (may be nil before init).
func HostRegistry() *hosts.Registry {
	return hostRegistry
}

// rejectTelemetryOnlyHost writes 503 JSON and returns true when host is telemetry-only.
// Callers must return nil when true: Fiber JSON() succeeds with nil error, so an error
// check would continue the handler and let ListApps overwrite the 503 with a 500.
func rejectTelemetryOnlyHost(c *fiber.Ctx) bool {
	h, ok := hosts.HostFromCtx(c)
	if !ok || h.Control {
		return false
	}
	_ = c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
		"error": fmt.Sprintf("host %q is telemetry-only (Dokku control disabled)", h.ID),
	})
	return true
}
