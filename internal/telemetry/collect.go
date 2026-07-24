package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	execpkg "github.com/pruvon/pruvon/internal/exec"
	"github.com/pruvon/pruvon/internal/hosts"
)

// CommandRunner is the exec.CommandRunner interface, re-exported for the telemetry package.
type CommandRunner = execpkg.CommandRunner

var httpClient = &http.Client{Timeout: 10 * time.Second}

// Collect gathers a telemetry snapshot for the given host.
// For local hosts it uses gopsutil + docker CLI via the runner.
// For SSH hosts with a TelemetryURL it fetches the remote cmdcenter JSON (best-effort).
// For SSH hosts without a TelemetryURL it runs docker CLI over the SSH runner.
func Collect(ctx context.Context, h hosts.Host, runner CommandRunner) (*Snapshot, error) {
	if h.TelemetryURL != "" {
		if snap, err := collectRemote(ctx, h); err == nil {
			return snap, nil
		}
	}

	return collectLocal(ctx, h, runner)
}

func collectLocal(ctx context.Context, h hosts.Host, runner CommandRunner) (*Snapshot, error) {
	hm, disks, err := collectHostLocal(ctx)
	if err != nil {
		// On SSH hosts without telemetry URL, gopsutil reads the *local* machine.
		// That's acceptable as a fallback; container stats still come from the remote docker.
		hm = HostMetrics{}
	}

	containers, cerr := collectContainers(ctx, runner)
	if cerr != nil {
		containers = []ContainerMetrics{}
	}

	return &Snapshot{
		HostName:   h.Name,
		HostID:     h.ID,
		Timestamp:  time.Now().UTC(),
		HostInfo:   hm,
		Containers: containers,
		Disks:      disks,
	}, nil
}

func collectRemote(ctx context.Context, h hosts.Host) (*Snapshot, error) {
	body, err := fetchTelemetryBody(ctx, h.TelemetryURL)
	if err != nil {
		return nil, err
	}
	snap, err := adaptRemoteSnapshot(body, h)
	if err == nil {
		return snap, nil
	}
	if alt := telemetrySnapshotURL(h.TelemetryURL); alt != "" && alt != h.TelemetryURL {
		body, ferr := fetchTelemetryBody(ctx, alt)
		if ferr != nil {
			return nil, err
		}
		return adaptRemoteSnapshot(body, h)
	}
	return nil, err
}

func fetchTelemetryBody(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("telemetry url returned %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func telemetrySnapshotURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	if strings.Contains(u, "/api/snapshot") {
		return u
	}
	return strings.TrimRight(u, "/") + "/api/snapshot"
}

// remoteSnapshot mirrors the cmdcenter JSON shape we adapt from.
type remoteSnapshot struct {
	Host struct {
		Hostname     string  `json:"hostname"`
		OS           string  `json:"os"`
		Kernel       string  `json:"kernel"`
		Arch         string  `json:"arch"`
		CPUs         int     `json:"cpus"`
		UptimeSec    float64 `json:"uptime_sec"`
		BootTimeUnix int64   `json:"boot_time_unix"`
		CPUPercent   float64 `json:"cpu_percent"`
		Load1        float64 `json:"load1"`
		Load5        float64 `json:"load5"`
		Load15       float64 `json:"load15"`
		MemTotal     uint64  `json:"mem_total"`
		MemUsed      uint64  `json:"mem_used"`
		MemPercent   float64 `json:"mem_percent"`
	} `json:"host"`
	Containers []struct {
		ID         string  `json:"id"`
		Name       string  `json:"name"`
		Image      string  `json:"image"`
		State      string  `json:"state"`
		Status     string  `json:"status"`
		CPUPercent float64 `json:"cpu_percent"`
		MemUsage   uint64  `json:"mem_usage"`
		MemLimit   uint64  `json:"mem_limit"`
	} `json:"containers"`
	Disks []struct {
		Mountpoint string  `json:"mountpoint"`
		Device     string  `json:"device"`
		FSType     string  `json:"fs_type"`
		Total      uint64  `json:"total"`
		Used       uint64  `json:"used"`
		Percent    float64 `json:"percent"`
	} `json:"disks"`
}

func adaptRemoteSnapshot(body []byte, h hosts.Host) (*Snapshot, error) {
	var rs remoteSnapshot
	if err := json.Unmarshal(body, &rs); err != nil {
		return nil, err
	}
	snap := &Snapshot{
		HostName:  h.Name,
		HostID:    h.ID,
		Timestamp: time.Now().UTC(),
		HostInfo: HostMetrics{
			Hostname:     rs.Host.Hostname,
			OS:           rs.Host.OS,
			Kernel:       rs.Host.Kernel,
			Arch:         rs.Host.Arch,
			CPUs:         rs.Host.CPUs,
			UptimeSec:    rs.Host.UptimeSec,
			BootTimeUnix: rs.Host.BootTimeUnix,
			CPUPercent:   rs.Host.CPUPercent,
			Load1:        rs.Host.Load1,
			Load5:        rs.Host.Load5,
			Load15:       rs.Host.Load15,
			MemTotal:     rs.Host.MemTotal,
			MemUsed:      rs.Host.MemUsed,
			MemPercent:   rs.Host.MemPercent,
		},
		Containers: make([]ContainerMetrics, 0, len(rs.Containers)),
		Disks:      make([]DiskMetrics, 0, len(rs.Disks)),
	}
	for _, c := range rs.Containers {
		snap.Containers = append(snap.Containers, ContainerMetrics{
			ID: c.ID, Name: c.Name, Image: c.Image, State: c.State, Status: c.Status,
			CPUPercent: c.CPUPercent, MemUsage: c.MemUsage, MemLimit: c.MemLimit,
		})
	}
	for _, d := range rs.Disks {
		snap.Disks = append(snap.Disks, DiskMetrics{
			Mountpoint: d.Mountpoint, Device: d.Device, FSType: d.FSType,
			Total: d.Total, Used: d.Used, Percent: d.Percent,
		})
	}
	return snap, nil
}

// collectContainers runs `docker stats --no-stream` and `docker ps -a` via the runner.
// Works for local hosts (sudo docker) and SSH hosts (ssh ... docker).
// Uses a single `docker stats --no-stream` call which is already parallel on the daemon.
func collectContainers(ctx context.Context, runner CommandRunner) ([]ContainerMetrics, error) {
	if runner == nil {
		return nil, fmt.Errorf("no command runner")
	}

	psOutput, err := runner.RunCommand("docker", "ps", "-a", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}

	statsMap, err := collectDockerStats(runner)
	if err != nil {
		statsMap = map[string]dockerStat{}
	}

	containers := []ContainerMetrics{}
	for _, line := range strings.Split(strings.TrimSpace(psOutput), "\n") {
		if line == "" {
			continue
		}
		var ps dockerPS
		if err := json.Unmarshal([]byte(line), &ps); err != nil {
			continue
		}
		cm := ContainerMetrics{
			ID:     ps.ID,
			Name:   ps.Names,
			Image:  ps.Image,
			State:  ps.State,
			Status: ps.Status,
		}
		if stat, ok := statsMap[ps.Names]; ok {
			cm.CPUPercent = stat.CPUPercent
			cm.MemUsage = stat.MemUsage
			cm.MemLimit = stat.MemLimit
		}
		containers = append(containers, cm)
	}
	return containers, nil
}

type dockerPS struct {
	ID     string `json:"ID"`
	Names  string `json:"Names"`
	Image  string `json:"Image"`
	State  string `json:"State"`
	Status string `json:"Status"`
}

type dockerStat struct {
	CPUPercent float64
	MemUsage   uint64
	MemLimit   uint64
}

// collectDockerStats parses `docker stats --no-stream --format` output.
// Real Docker exposes MemUsage as "used / limit" (e.g. "50MiB / 512MiB").
// Format: Name,CPUPerc,MemUsage per line.
func collectDockerStats(runner CommandRunner) (map[string]dockerStat, error) {
	output, err := runner.RunCommand("docker", "stats", "--no-stream",
		"--format", "{{.Name}},{{.CPUPerc}},{{.MemUsage}}")
	if err != nil {
		return nil, err
	}

	out := make(map[string]dockerStat)
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ",", 3)
		if len(parts) < 3 {
			continue
		}
		name := strings.TrimPrefix(parts[0], "/")
		cpu := parseCPUPercent(parts[1])
		memUsed, memLimit := parseMemPair(parts[2])
		out[name] = dockerStat{
			CPUPercent: cpu,
			MemUsage:   memUsed,
			MemLimit:   memLimit,
		}
	}
	return out, nil
}

func parseCPUPercent(s string) float64 {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "%")
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}

// parseMemPair parses docker stats MemUsage ("50MiB / 512MiB" or just "50MiB").
func parseMemPair(s string) (uint64, uint64) {
	s = strings.TrimSpace(s)
	if s == "" || s == "--" {
		return 0, 0
	}
	// Prefer "used / limit" split.
	if i := strings.Index(s, " / "); i >= 0 {
		return parseSize(s[:i]), parseSize(s[i+3:])
	}
	if i := strings.Index(s, "/"); i >= 0 {
		return parseSize(s[:i]), parseSize(s[i+1:])
	}
	return parseSize(s), 0
}

// parseSize parses docker stats human-readable sizes (e.g. "123.4MiB", "1.5GiB").
func parseSize(s string) uint64 {
	if s == "" || s == "--" {
		return 0
	}
	var f float64
	var unit string
	fmt.Sscanf(s, "%f%s", &f, &unit)
	multiplier := uint64(1)
	switch strings.TrimSpace(unit) {
	case "kB", "KB":
		multiplier = 1000
	case "MB", "MiB":
		multiplier = 1024 * 1024
	case "GB", "GiB":
		multiplier = 1024 * 1024 * 1024
	case "TB", "TiB":
		multiplier = 1024 * 1024 * 1024 * 1024
	case "B":
		multiplier = 1
	}
	return uint64(f * float64(multiplier))
}
