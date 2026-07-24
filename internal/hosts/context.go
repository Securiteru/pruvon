package hosts

import (
	execpkg "github.com/pruvon/pruvon/internal/exec"

	"github.com/gofiber/fiber/v2"
)

// Fiber Locals keys for the selected host and its command runner.
const (
	LocalHostKey   = "pruvon_host"
	LocalRunnerKey = "pruvon_host_runner"
	CookieName     = "pruvon_host"
	HeaderName     = "X-Pruvon-Host"
	QueryParam     = "host"
)

// WithHostLocals stores the selected host and runner on the request context.
func WithHostLocals(c *fiber.Ctx, h Host, runner execpkg.CommandRunner) {
	c.Locals(LocalHostKey, h)
	c.Locals(LocalRunnerKey, runner)
}

// HostFromCtx returns the host stored by middleware, if any.
func HostFromCtx(c *fiber.Ctx) (Host, bool) {
	if c == nil {
		return Host{}, false
	}
	v := c.Locals(LocalHostKey)
	if v == nil {
		return Host{}, false
	}
	h, ok := v.(Host)
	return h, ok
}

// RunnerFromCtx returns the request-scoped command runner, if any.
func RunnerFromCtx(c *fiber.Ctx) (execpkg.CommandRunner, bool) {
	if c == nil {
		return nil, false
	}
	v := c.Locals(LocalRunnerKey)
	if v == nil {
		return nil, false
	}
	runner, ok := v.(execpkg.CommandRunner)
	return runner, ok
}
