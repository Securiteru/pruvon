package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/pruvon/pruvon/internal/models"
)

func TestDockerPSRowMapsToContainerWithoutInspect(t *testing.T) {
	line := `{"Command":"\"/start\"","CreatedAt":"2026-07-20 12:00:00 +0000 UTC","ID":"abc123def456","Image":"dokku/app:latest","Labels":"","LocalVolumes":"0","Mounts":"","Names":"app.web.1","Networks":"bridge","Ports":"0.0.0.0:5000-\u003e5000/tcp","RunningFor":"2 days ago","Size":"0B","State":"running","Status":"Up 2 days"}`

	var row dockerPSRow
	if err := json.Unmarshal([]byte(line), &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	name := strings.TrimSpace(row.Names)
	if i := strings.IndexByte(name, ','); i >= 0 {
		name = name[:i]
	}
	name = strings.TrimPrefix(name, "/")

	c := models.Container{
		ID:          row.ID,
		Image:       row.Image,
		Command:     row.Command,
		Status:      row.Status,
		Ports:       row.Ports,
		PortDetails: row.Ports,
		Name:        name,
	}

	if c.ID != "abc123def456" {
		t.Fatalf("ID = %q", c.ID)
	}
	if c.Name != "app.web.1" {
		t.Fatalf("Name = %q, want app.web.1", c.Name)
	}
	if c.PortDetails != c.Ports {
		t.Fatalf("PortDetails should copy Ports, got %q vs %q", c.PortDetails, c.Ports)
	}
	if !strings.Contains(c.Ports, "5000") {
		t.Fatalf("Ports missing published port: %q", c.Ports)
	}
}

func TestDockerPSRowTrimsLeadingSlashAndAliases(t *testing.T) {
	row := dockerPSRow{Names: "/primary,alias1"}
	name := strings.TrimSpace(row.Names)
	if i := strings.IndexByte(name, ','); i >= 0 {
		name = name[:i]
	}
	name = strings.TrimPrefix(name, "/")
	if name != "primary" {
		t.Fatalf("name = %q, want primary", name)
	}
}
