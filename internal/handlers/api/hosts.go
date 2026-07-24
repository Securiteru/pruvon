package api

import (
	"context"
	"time"

	"github.com/pruvon/pruvon/internal/dokku"
	"github.com/pruvon/pruvon/internal/hosts"
	"github.com/pruvon/pruvon/internal/telemetry"

	"github.com/gofiber/fiber/v2"
)

// SetupHostsRoutes registers multi-host control endpoints.
func SetupHostsRoutes(app *fiber.App) {
	app.Get("/api/hosts", handleHostsList)
	app.Post("/api/hosts/:id/select", handleHostSelect)
}

// SetupTelemetryRoutes registers telemetry endpoints.
func SetupTelemetryRoutes(app *fiber.App) {
	app.Get("/api/telemetry", handleTelemetryCurrent)
	app.Get("/api/telemetry/:id", handleTelemetryByID)
}

func handleHostsList(c *fiber.Ctx) error {
	reg := HostRegistry()
	if reg == nil {
		return c.JSON([]hosts.PublicView{})
	}
	list := reg.List()
	out := make([]hosts.PublicView, 0, len(list))
	for _, h := range list {
		out = append(out, h.Public())
	}
	current, _ := hosts.HostFromCtx(c)
	return c.JSON(fiber.Map{
		"hosts":   out,
		"current": current.ID,
		"default": reg.DefaultID(),
	})
}

func handleHostSelect(c *fiber.Ctx) error {
	reg := HostRegistry()
	if reg == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "host registry not configured"})
	}
	id := c.Params("id")
	h, ok := reg.Get(id)
	if !ok || !h.Enabled {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "host not found"})
	}
	c.Cookie(&fiber.Cookie{
		Name:     hosts.CookieName,
		Value:    h.ID,
		Path:     "/",
		HTTPOnly: true,
		SameSite: "Lax",
		Expires:  time.Now().Add(365 * 24 * time.Hour),
	})
	hosts.WithHostLocals(c, h, reg.Runner(h.ID))
	return c.JSON(fiber.Map{"ok": true, "host": h.Public()})
}

func handleTelemetryCurrent(c *fiber.Ctx) error {
	reg := HostRegistry()
	if reg == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "host registry not configured"})
	}
	h, ok := hosts.HostFromCtx(c)
	if !ok {
		h = reg.Default()
	}
	return writeTelemetry(c, h, Runner(c))
}

func handleTelemetryByID(c *fiber.Ctx) error {
	reg := HostRegistry()
	if reg == nil {
		return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{"error": "host registry not configured"})
	}
	id := c.Params("id")
	h, ok := reg.Get(id)
	if !ok {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "host not found"})
	}
	return writeTelemetry(c, h, reg.Runner(h.ID))
}

func writeTelemetry(c *fiber.Ctx, h hosts.Host, runner dokku.CommandRunner) error {
	ctx, cancel := context.WithTimeout(c.Context(), 20*time.Second)
	defer cancel()
	snap, err := telemetry.Collect(ctx, h, runner)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(snap)
}
