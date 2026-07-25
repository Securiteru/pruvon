# Multi-host Dokku control

This Securiteru fork lets one Pruvon instance control multiple Dokku hosts and show per-host telemetry.

## Overview

Upstream Pruvon is single-host only: every Dokku command runs as `sudo -n -u dokku dokku ...` on the local machine.

With multi-host enabled:

1. Each request resolves a **selected host** (query `host` → header `X-Pruvon-Host` → cookie `pruvon_host` → default).
2. Handlers use a **request-scoped command runner** for that host.
3. Local hosts still use the existing sudo-dokku path.
4. SSH hosts shell out to the system `ssh` binary (works with Tailscale + agent keys).

## Configure two SceneXtras hosts

Edit `/etc/pruvon.yml` (or `pruvon.yml` for local dev):

```yaml
hosts:
  - id: agent-helper
    name: Agent Helper
    mode: ssh
    control: false   # telemetry only until SSH works (default true)
    ssh_user: azureuser
    ssh_host: 100.73.253.25
    ssh_port: 22
    # Optional: cmdcenter snapshot URL (Tailscale Serve)
    telemetry_url: https://agent-helper.tail224847.ts.net:9800/api/snapshot
    enabled: true

  - id: dokku-prod
    name: Dokku Prod
    mode: ssh
    ssh_user: root
    ssh_host: 100.100.104.101   # gcp-dokku-prod Tailscale IP
    ssh_port: 22
    enabled: true
```

### Telemetry-only hosts (`control: false`)

When SSH (or local Dokku) is unavailable but you still want metrics:

- Set `control: false` on the host.
- Host remains listed and selectable in the UI (labeled **telemetry**).
- Telemetry still works via `telemetry_url` (or local gopsutil when applicable).
- Dokku/docker control ops fail immediately with a clear error — no SSH attempt.
- Web `/apps` and API app list return **503** with a friendly message instead of raw SSH errors.

`control` defaults to **true** when omitted.

When `hosts` is omitted or empty, Pruvon creates a single implicit host:

| Field | Value |
| --- | --- |
| id | `local` |
| name | `Local` |
| mode | `local` |

Restart after config changes:

```bash
sudo systemctl restart pruvon
```

## SSH requirements

- The Pruvon process user must be able to run `ssh` non-interactively to each host.
- Prefer Tailscale IPs (or MagicDNS names) so traffic stays on the mesh.
- Use either:
  - an SSH agent with keys loaded, or
  - `ssh_key_path` pointing at a private key readable by the Pruvon user.
- Remote SSH runner always wraps commands as `sudo -n docker ...` and `sudo -n -u dokku dokku ...` (passwordless sudo; not docker-group membership).
- BatchMode is forced (`-o BatchMode=yes`); password prompts will fail.

Test from the Pruvon host:

```bash
ssh -o BatchMode=yes azureuser@100.73.253.25 'sudo -n -u dokku dokku version'
ssh -o BatchMode=yes -p 2222 azureuser@100.100.104.101 'sudo -n docker ps'
```

## API

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/api/hosts` | List hosts `{hosts, current, default}` |
| `POST` | `/api/hosts/:id/select` | Set `pruvon_host` cookie |
| `GET` | `/api/telemetry` | Snapshot for selected host |
| `GET` | `/api/telemetry/:id` | Snapshot for a specific host |

All require authentication (same session as the rest of Pruvon).

Select a host from the CLI:

```bash
curl -s -b cookies.txt -c cookies.txt -X POST http://127.0.0.1:8080/api/hosts/dokku-prod/select
curl -s -b cookies.txt http://127.0.0.1:8080/api/telemetry | jq .
```

Or pass `?host=dokku-prod` once; middleware will set the cookie.

## Telemetry

`GET /api/telemetry` returns a redacted snapshot:

- Host CPU %, load, memory, uptime (via gopsutil on local; via `telemetry_url` when set)
- Disk usage for `/` and `/data`
- Container list + stats via `docker ps -a` and `docker stats --no-stream` through the host runner

**Never included:** env vars, secrets, container labels, or config blobs.

Optional `telemetry_url` on a host config points at a cmdcenter-style HTTP endpoint (`.../api/snapshot`). When set, Pruvon GETs that URL first (best-effort) and adapts the JSON. If the base URL returns non-JSON HTML, it retries `.../api/snapshot`. On failure it falls back to docker CLI via the runner.

## UI

- Sidebar host `<select>` appears when more than one host is configured.
- Dashboard shows a telemetry strip (CPU / mem / load / containers / disk) for the current host.

## Backward compatibility

- Existing configs without `hosts:` keep working (implicit local host).
- Package-level runners remain as fallbacks when middleware has not set Locals (tests, background jobs).
- Auth, login, and scoped users are unchanged.

## Limitations / remaining work

- WebSocket terminal / log streams still use the package default runner in some paths; full multi-host WS migration is follow-up.
- Local gopsutil metrics on an SSH-selected host reflect the **Pruvon machine**, not the remote, unless `telemetry_url` is set.
- Backup cron (`pruvon -backup auto`) always runs against the local Dokku install.
