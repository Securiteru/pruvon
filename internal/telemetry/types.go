package telemetry

import "time"

// Snapshot is the JSON wire shape returned by /api/telemetry.
// It never contains env vars, secrets, or container labels.
type Snapshot struct {
	HostID     string             `json:"host_id"`
	HostName   string             `json:"host_name"`
	Timestamp  time.Time          `json:"timestamp"`
	HostInfo   HostMetrics        `json:"host"`
	Containers []ContainerMetrics `json:"containers"`
	Disks      []DiskMetrics      `json:"disks"`
}

// HostMetrics is the host-level resource snapshot.
type HostMetrics struct {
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
}

// DiskMetrics is one mounted filesystem's usage.
type DiskMetrics struct {
	Mountpoint string  `json:"mountpoint"`
	Device     string  `json:"device"`
	FSType     string  `json:"fs_type"`
	Total      uint64  `json:"total"`
	Used       uint64  `json:"used"`
	Percent    float64 `json:"percent"`
}

// ContainerMetrics is a redacted per-container stats row.
// No Env, Config, or Labels are included — secret-leak vectors.
type ContainerMetrics struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Image      string  `json:"image"`
	State      string  `json:"state"`
	Status     string  `json:"status"`
	CPUPercent float64 `json:"cpu_percent"`
	MemUsage   uint64  `json:"mem_usage"`
	MemLimit   uint64  `json:"mem_limit"`
}
