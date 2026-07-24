package telemetry

import (
	"context"
	"runtime"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
)

// collectHostLocal gathers host-level metrics via gopsutil.
// Works on the local machine; for SSH hosts the caller should hit TelemetryURL instead.
func collectHostLocal(ctx context.Context) (HostMetrics, []DiskMetrics, error) {
	if err := ctx.Err(); err != nil {
		return HostMetrics{}, nil, err
	}

	h, err := host.InfoWithContext(ctx)
	if err != nil {
		return HostMetrics{}, nil, err
	}

	cpuPct, err := cpu.PercentWithContext(ctx, 0, false)
	cpuVal := 0.0
	if err == nil && len(cpuPct) > 0 {
		cpuVal = cpuPct[0]
	}

	cpuCount, err := cpu.CountsWithContext(ctx, true)
	if err != nil || cpuCount <= 0 {
		cpuCount = runtime.NumCPU()
	}

	avg, _ := load.AvgWithContext(ctx)
	var load1, load5, load15 float64
	if avg != nil {
		load1, load5, load15 = avg.Load1, avg.Load5, avg.Load15
	}

	vm, err := mem.VirtualMemoryWithContext(ctx)
	var memTotal, memUsed uint64
	var memPct float64
	if err == nil && vm != nil {
		memTotal = vm.Total
		memUsed = vm.Used
		memPct = vm.UsedPercent
	}

	disks := collectDisksLocal(ctx)

	return HostMetrics{
		Hostname:     h.Hostname,
		OS:           h.OS,
		Kernel:       h.KernelVersion,
		Arch:         h.KernelArch,
		CPUs:         cpuCount,
		UptimeSec:    float64(h.Uptime),
		BootTimeUnix: int64(h.BootTime),
		CPUPercent:   cpuVal,
		Load1:        load1,
		Load5:        load5,
		Load15:       load15,
		MemTotal:     memTotal,
		MemUsed:      memUsed,
		MemPercent:   memPct,
	}, disks, nil
}

// collectDisksLocal returns usage for "/" and "/data" mountpoints.
// Other mounts are skipped to keep the snapshot readable.
func collectDisksLocal(ctx context.Context) []DiskMetrics {
	keep := map[string]bool{"/": true, "/data": true}
	parts, err := disk.PartitionsWithContext(ctx, false)
	if err != nil {
		return nil
	}
	var out []DiskMetrics
	seen := map[string]bool{}
	for _, p := range parts {
		if !keep[p.Mountpoint] || seen[p.Mountpoint] {
			continue
		}
		seen[p.Mountpoint] = true
		usage, err := disk.UsageWithContext(ctx, p.Mountpoint)
		if err != nil {
			continue
		}
		out = append(out, DiskMetrics{
			Mountpoint: p.Mountpoint,
			Device:     p.Device,
			FSType:     p.Fstype,
			Total:      usage.Total,
			Used:       usage.Used,
			Percent:    usage.UsedPercent,
		})
	}
	return out
}
