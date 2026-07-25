package api

import (
	"encoding/json"
	"fmt"
	"github.com/pruvon/pruvon/internal/docker"
	"github.com/pruvon/pruvon/internal/models"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// SetupDockerRoutes registers all Docker-related routes
func SetupDockerRoutes(app *fiber.App) {
	app.Get("/api/docker/stats", handleDockerStats)
	app.Post("/api/docker/prune", handleDockerPrune)
	app.Get("/api/docker/containers", handleListContainers)
	app.Get("/api/docker/containers/:id/logs", handleContainerLogs)
	app.Get("/api/docker/containers/:id/logs/stream", handleContainerLogsStream)
	app.Post("/api/docker/containers/:id/start", handleStartContainer)
	app.Post("/api/docker/containers/:id/stop", handleStopContainer)
	app.Post("/api/docker/containers/:id/restart", handleRestartContainer)
	app.Delete("/api/docker/containers/:id", handleRemoveContainer)
}

// handleDockerStats returns statistics about Docker (moved from others.go)
func handleDockerStats(c *fiber.Ctx) error {
	stats, err := docker.GetDockerStats(Runner(c))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Docker statistics could not be retrieved: %v", err),
		})
	}
	return c.JSON(stats)
}

// handleDockerPrune removes unused Docker resources (moved from others.go)
func handleDockerPrune(c *fiber.Ctx) error {
	_, err := Runner(c).RunCommand("docker", "system", "prune", "--force")
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Docker cleanup failed: %v", err),
		})
	}
	return c.SendStatus(fiber.StatusOK)
}

// dockerPSRow matches fields from `docker ps -a --format {{json .}}`.
type dockerPSRow struct {
	ID      string `json:"ID"`
	Image   string `json:"Image"`
	Command string `json:"Command"`
	Status  string `json:"Status"`
	Ports   string `json:"Ports"`
	Names   string `json:"Names"`
}

func handleListContainers(c *fiber.Ctx) error {
	output, err := Runner(c).RunCommand("docker", "ps", "-a", "--format", "{{json .}}")
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to list containers: %v", err),
		})
	}

	lines := strings.Split(strings.TrimSpace(output), "\n")
	containers := make([]models.Container, 0, len(lines))

	for _, line := range lines {
		if line == "" {
			continue
		}

		var row dockerPSRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": fmt.Sprintf("Failed to parse container information: %v", err),
			})
		}

		name := strings.TrimSpace(row.Names)
		if i := strings.IndexByte(name, ','); i >= 0 {
			name = name[:i]
		}
		name = strings.TrimPrefix(name, "/")

		container := models.Container{
			ID:          row.ID,
			Image:       row.Image,
			Command:     row.Command,
			Status:      row.Status,
			Ports:       row.Ports,
			PortDetails: row.Ports,
			Name:        name,
		}
		containers = append(containers, container)
	}

	return c.JSON(containers)
}

// handleContainerLogs returns logs for a specific container
func handleContainerLogs(c *fiber.Ctx) error {
	containerId := c.Params("id")
	if containerId == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Container ID is required",
		})
	}

	// Get the number of log lines to return
	lines := c.Query("lines", "100")

	// Get container logs
	output, err := Runner(c).RunCommand("docker", "logs", "--tail", lines, containerId)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to get container logs: %v", err),
		})
	}

	return c.JSON(fiber.Map{
		"logs": output,
	})
}

// handleContainerLogsStream sets up WebSocket connection for streaming container logs
func handleContainerLogsStream(c *fiber.Ctx) error {
	// This is a placeholder - actual WebSocket handling will be done in routes/ws/docker.go
	return c.SendStatus(fiber.StatusNotImplemented)
}

// handleStartContainer starts a stopped container
func handleStartContainer(c *fiber.Ctx) error {
	containerId := c.Params("id")
	if containerId == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Container ID is required",
		})
	}

	_, err := Runner(c).RunCommand("docker", "start", containerId)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to start container: %v", err),
		})
	}

	return c.SendStatus(fiber.StatusOK)
}

// handleStopContainer stops a running container
func handleStopContainer(c *fiber.Ctx) error {
	containerId := c.Params("id")
	if containerId == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Container ID is required",
		})
	}

	_, err := Runner(c).RunCommand("docker", "stop", containerId)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to stop container: %v", err),
		})
	}

	return c.SendStatus(fiber.StatusOK)
}

// handleRestartContainer restarts a container
func handleRestartContainer(c *fiber.Ctx) error {
	containerId := c.Params("id")
	if containerId == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Container ID is required",
		})
	}

	_, err := Runner(c).RunCommand("docker", "restart", containerId)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to restart container: %v", err),
		})
	}

	return c.SendStatus(fiber.StatusOK)
}

// handleRemoveContainer removes a container
func handleRemoveContainer(c *fiber.Ctx) error {
	containerId := c.Params("id")
	if containerId == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Container ID is required",
		})
	}

	// Check if force parameter is provided
	force := c.Query("force", "false")
	args := []string{"rm"}
	if force == "true" {
		args = append(args, "-f")
	}
	args = append(args, containerId)

	_, err := Runner(c).RunCommand("docker", args...)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": fmt.Sprintf("Failed to remove container: %v", err),
		})
	}

	return c.SendStatus(fiber.StatusOK)
}
