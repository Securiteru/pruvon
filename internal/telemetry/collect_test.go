package telemetry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/pruvon/pruvon/internal/hosts"
)

type mockRunner struct {
	outputs map[string]string
	errs    map[string]error
}

func (m *mockRunner) RunCommand(command string, args ...string) (string, error) {
	key := command + " " + strings.Join(args, " ")
	if err, ok := m.errs[key]; ok {
		return m.outputs[key], err
	}
	if out, ok := m.outputs[key]; ok {
		return out, nil
	}
	for k, out := range m.outputs {
		if strings.HasPrefix(key, k) || strings.HasPrefix(k, key) {
			return out, nil
		}
	}
	return "", nil
}

func (m *mockRunner) StartPTY(command string, args ...string) (*os.File, error) {
	return nil, nil
}

func TestCollectContainers_ParseDockerPS(t *testing.T) {
	r := &mockRunner{
		outputs: map[string]string{
			"docker ps -a --format {{json .}}": `{"ID":"abc123","Names":"web","Image":"nginx","State":"running","Status":"Up 2 hours"}` + "\n" + `{"ID":"def456","Names":"db","Image":"postgres","State":"exited","Status":"Exited"}`,
			"docker stats --no-stream --format {{.Name}},{{.CPUPerc}},{{.MemUsage}}": "web,1.50%,50.0MiB / 512MiB\ndb,0.00%,10.0MiB / 256MiB",
		},
	}
	containers, err := collectContainers(context.Background(), r)
	if err != nil {
		t.Fatalf("collectContainers: %v", err)
	}
	if len(containers) != 2 {
		t.Fatalf("expected 2 containers, got %d", len(containers))
	}
	web := containers[0]
	if web.Name != "web" || web.CPUPercent != 1.5 {
		t.Fatalf("web container wrong: %+v", web)
	}
	if web.MemUsage != 50*1024*1024 {
		t.Fatalf("web mem usage = %d, want %d", web.MemUsage, 50*1024*1024)
	}
	if web.MemLimit != 512*1024*1024 {
		t.Fatalf("web mem limit = %d, want %d", web.MemLimit, 512*1024*1024)
	}
}

func TestCollectContainers_NoRunner(t *testing.T) {
	_, err := collectContainers(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error with nil runner")
	}
}

func TestParseSize(t *testing.T) {
	cases := []struct {
		in   string
		want uint64
	}{
		{"50.0MiB", 50 * 1024 * 1024},
		{"1.5GiB", uint64(1.5 * 1024 * 1024 * 1024)},
		{"0B", 0},
		{"--", 0},
		{"", 0},
	}
	for _, c := range cases {
		got := parseSize(c.in)
		if got != c.want {
			t.Errorf("parseSize(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}

func TestParseCPUPercent(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"1.50%", 1.5},
		{"0.00%", 0},
		{"100.00%", 100},
		{"", 0},
	}
	for _, c := range cases {
		got := parseCPUPercent(c.in)
		if got != c.want {
			t.Errorf("parseCPUPercent(%q) = %f, want %f", c.in, got, c.want)
		}
	}
}

func TestCollect_LocalHost(t *testing.T) {
	h := hosts.Host{ID: "local", Name: "Local", Mode: hosts.ModeLocal}
	r := &mockRunner{
		outputs: map[string]string{
			"docker ps -a --format {{json .}}": "",
			"docker stats --no-stream --format {{.Name}},{{.CPUPerc}},{{.MemUsage}}": "",
		},
	}
	snap, err := Collect(context.Background(), h, r)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if snap.HostID != "local" {
		t.Fatalf("host id = %q", snap.HostID)
	}
	if snap.Containers == nil {
		t.Fatal("containers nil")
	}
}

func TestAdaptRemoteSnapshot(t *testing.T) {
	body := []byte(`{
		"host": {"hostname":"agent-helper","os":"linux","cpu_percent":42.5,"mem_total":8589934592,"mem_used":4294967296,"mem_percent":50.0},
		"containers": [{"id":"abc","name":"web","image":"nginx","state":"running","cpu_percent":1.0,"mem_usage":1048576,"mem_limit":10485760}],
		"disks": [{"mountpoint":"/","device":"/dev/sda1","fs_type":"ext4","total":10737418240,"used":5368709120,"percent":50.0}]
	}`)
	h := hosts.Host{ID: "remote", Name: "Remote"}
	snap, err := adaptRemoteSnapshot(body, h)
	if err != nil {
		t.Fatalf("adapt: %v", err)
	}
	if snap.HostInfo.Hostname != "agent-helper" {
		t.Fatalf("hostname = %q", snap.HostInfo.Hostname)
	}
	if snap.HostInfo.CPUPercent != 42.5 {
		t.Fatalf("cpu = %f", snap.HostInfo.CPUPercent)
	}
	if len(snap.Containers) != 1 || snap.Containers[0].Name != "web" {
		t.Fatalf("containers wrong: %+v", snap.Containers)
	}
	if len(snap.Disks) != 1 || snap.Disks[0].Mountpoint != "/" {
		t.Fatalf("disks wrong: %+v", snap.Disks)
	}
}

func TestTelemetrySnapshotURL(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"", ""},
		{"https://agent-helper.example:9800/", "https://agent-helper.example:9800/api/snapshot"},
		{"https://agent-helper.example:9800", "https://agent-helper.example:9800/api/snapshot"},
		{"https://agent-helper.example:9800/api/snapshot", "https://agent-helper.example:9800/api/snapshot"},
		{"https://agent-helper.example:9800/api/snapshot/", "https://agent-helper.example:9800/api/snapshot/"},
	}
	for _, c := range cases {
		got := telemetrySnapshotURL(c.in)
		if got != c.want {
			t.Errorf("telemetrySnapshotURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestCollectRemote_FallsBackToAPISnapshot(t *testing.T) {
	htmlHits := 0
	jsonHits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			htmlHits++
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body>cmdcenter ui</body></html>"))
		case "/api/snapshot":
			jsonHits++
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"host":{"hostname":"agent-helper","cpus":16},"containers":[],"disks":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	h := hosts.Host{ID: "remote", Name: "Remote", TelemetryURL: srv.URL + "/"}
	snap, err := collectRemote(context.Background(), h)
	if err != nil {
		t.Fatalf("collectRemote: %v", err)
	}
	if snap.HostInfo.Hostname != "agent-helper" {
		t.Fatalf("hostname = %q", snap.HostInfo.Hostname)
	}
	if htmlHits != 1 || jsonHits != 1 {
		t.Fatalf("hits html=%d json=%d, want 1 each", htmlHits, jsonHits)
	}
}
