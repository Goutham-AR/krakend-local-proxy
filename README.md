# krakend-local-proxy

> ⚠️ **Internal tool.** This project is purpose-built for internal use and is tightly coupled to our company's KrakenD gateway configuration layout (`service.json` + `plugins.json`, Azure DevOps pipeline, workspace structure). It is not designed as a general-purpose tool.

A local reverse-proxy server that reads your KrakenD configuration files (`service.json` + `plugins.json`) and starts a fully functional gateway instance you can run on your machine.

Instead of committing a config change and waiting through the full Azure DevOps pipeline (CommitTracker → Validator → MongoDB Sync → KrakenD Build → Docker Build → K8s Deploy), you can start this proxy locally and point your frontend or other services at it — all in seconds.

Supports **single-workspace** (backward-compatible) and **multi-workspace** mode.

---

## How It Works

Each workspace's `services` directory contains the KrakenD configuration for every downstream service:

```
services/
  billing-apis/
    v1/
      service.json   ← OpenAPI spec: info.host = downstream URL
      plugins.json   ← KrakenD plugin config (auth, headers, etc.)
    v2/
      ...
```

`krakend-local-proxy` parses these files and builds a route table:

```
(HTTP method, /<workspace-prefix>/<description>) → (info.host, /api/path/key)
```

For example:
- Frontend calls:  `POST /fms/v1/billing/periods`
- Proxy forwards:  `POST https://dev-billing-api.app.fintech.com/api/v1/billing/periods`

---

## Installation

### From source (requires Go 1.21+)

```bash
cd krakend_proxy
go build -o krakend-local-proxy .
```

### Install to PATH

```bash
make install
```

### Cross-compile for Linux

```bash
make build-linux
```

---

## Quick Start

### Single Workspace (backward compatible)

```bash
# Start the proxy reading config from the fms/services directory
krakend-local-proxy --config ../fms/services --prefix /fms

# Point your frontend to:
#   http://localhost:8080/fms/<route>
```

### Multi-Workspace

Create a `workspaces.yaml` file:

```yaml
workspaces:
  - name: fms
    prefix: /fms
    services_dir: ../fms/services

  - name: data-platform
    prefix: /data-platform
    services_dir: ../data-platform/services

  - name: analytics
    prefix: /analytics
    services_dir: ../analytics/services
```

Then start the proxy:

```bash
krakend-local-proxy --workspaces ./workspaces.yaml
```

All workspaces are loaded simultaneously. Routes for each workspace are registered under their respective prefix:
- `/fms/v1/billing/periods` → fms downstream
- `/data-platform/v1/reports` → data-platform downstream

---

## Testing a Single Service Locally

This is the primary use case. Run your local service on any port and override just that service:

```bash
# 1. Start your local service
cd billing-api
dotnet run --urls="http://localhost:5001"

# 2. Start the proxy with the override (global — applies to all workspaces with billing-apis)
krakend-local-proxy \
  --config ../fms/services \
  --override billing-apis=http://localhost:5001

# 3. Or scope the override to a specific workspace
krakend-local-proxy \
  --workspaces ./workspaces.yaml \
  --override fms:billing-apis=http://localhost:5001

# 4. Configure your frontend to use the local proxy
# In your .env or config:
#   API_GATEWAY_URL=http://localhost:8080
```

---

## CLI Reference

### `krakend-local-proxy` (default — start proxy)

```
krakend-local-proxy [flags]

Flags:
  --workspaces string    Path to workspaces.yaml for multi-workspace mode
  --config string        Path to the services configuration directory (single-workspace mode, default: "./services")
  --port int             Port to listen on (default: 8080)
  --prefix string        Gateway path prefix for all routes (single-workspace mode, default: "/fms")
  --override strings     Override a service host: [workspace:]service-name=http://localhost:PORT
                         Global (all workspaces):   --override billing-apis=http://localhost:5001
                         Workspace-scoped:           --override fms:billing-apis=http://localhost:5001
                         Can be specified multiple times.
  --dry-run              Print route table and exit without starting the server
  --log-level string     Log level: debug, info, warn, error (default: "info")
  --watch                Watch config files for changes and reload automatically
  -h, --help             Help for krakend-local-proxy
  -v, --version          Version info
```

When `--workspaces` is provided, `--config` and `--prefix` are ignored.

### `krakend-local-proxy resolve` — resolve a gateway path to its downstream URL

Look up a KrakenD gateway path and print the matching downstream service URL(s).
Useful when you need to know what service backs a given route, or to verify path parameters before debugging.

```
krakend-local-proxy resolve <gateway-path> [flags]

Flags:
  -m, --method string      Filter by HTTP method (GET, POST, PUT, DELETE, PATCH)
  --workspaces string      Path to workspaces.yaml (multi-workspace mode)
  --config string          Path to services directory (single-workspace mode, default: "./services")
  --prefix string          Gateway path prefix (single-workspace mode, default: "/fms")
```

**Examples:**

```bash
# Resolve all methods for a path (multi-workspace)
krakend-local-proxy resolve /fms/billing/v1/periods --workspaces ./workspaces.yaml

# Filter by method
krakend-local-proxy resolve /fms/billing/v1/periods --method GET --workspaces ./workspaces.yaml

# Concrete path matched against a parameterised pattern
# /fms/billing/v1/periods/abc-123 matches /fms/billing/v1/periods/{id}
krakend-local-proxy resolve /fms/billing/v1/periods/abc-123 --workspaces ./workspaces.yaml

# Single-workspace mode
krakend-local-proxy resolve /fms/billing/v1/periods --config ../fms/services --prefix /fms
```

**Sample output:**

```
METHOD  GATEWAY PATH               DOWNSTREAM URL                                              SERVICE       VERSION  WORKSPACE
──────  ────────────               ──────────────                                              ───────       ───────  ─────────
GET     /fms/billing/v1/periods    https://dev-billing-api.app.fintech.com/api/v1/periods      billing-apis  v1       fms
POST    /fms/billing/v1/periods    https://dev-billing-api.app.fintech.com/api/v1/periods      billing-apis  v1       fms
```

### Override Scoping

Overrides support an optional `workspace:` prefix to avoid service-name collisions across workspaces:

| Format | Effect |
|--------|--------|
| `service-name=http://...` | Global — applies to all workspaces that contain this service |
| `workspace:service-name=http://...` | Scoped — applies only to that workspace |

Resolution order: **workspace-scoped** → **global** → **original downstream host**

### Examples

```bash
# Dry run — print all routes and exit
krakend-local-proxy --workspaces ./workspaces.yaml --dry-run

# Override multiple services (global)
krakend-local-proxy --workspaces ./workspaces.yaml \
  --override billing-apis=http://localhost:5001 \
  --override auth-apis=http://localhost:5002

# Override scoped to specific workspaces
krakend-local-proxy --workspaces ./workspaces.yaml \
  --override fms:billing-apis=http://localhost:5001 \
  --override data-platform:auth-apis=http://localhost:5002

# Single-workspace with custom port and prefix
krakend-local-proxy --config ../fms/services --port 9090 --prefix /api

# Enable hot reload (auto-restart when service.json changes)
krakend-local-proxy --workspaces ./workspaces.yaml --watch

# Verbose debug logging
krakend-local-proxy --workspaces ./workspaces.yaml --log-level debug
```

---

## Utility Endpoints

| Endpoint | Description |
|----------|-------------|
| `GET /__proxy/health` | Health check — returns `{"status":"ok"}` |
| `GET /__proxy/routes` | JSON list of all registered routes with downstream URLs |
| `GET /__proxy/routes?workspace=fms` | Filter routes by workspace |

The routes endpoint is useful to verify that your config loaded correctly and that overrides are applied:

```bash
# All routes
curl http://localhost:8080/__proxy/routes | jq '.[] | select(.service_name == "billing-apis")'

# Routes for a specific workspace
curl http://localhost:8080/__proxy/routes?workspace=data-platform | jq '.[].gateway_path'
```

Each route entry now includes a `workspace` field:

```json
{
  "method": "POST",
  "gateway_path": "/fms/v1/billing/periods",
  "downstream_url": "https://dev-billing-api.app.fintech.com/api/v1/billing/periods",
  "service_name": "billing-apis",
  "version": "v1",
  "route_name": "FMS-billing-periods",
  "override_active": false,
  "protocol": "http",
  "workspace": "fms"
}
```

---

## How the Config Is Interpreted

### `service.json` fields used

| Field | Role |
|-------|------|
| `info.host` | Downstream base URL (e.g., `https://dev-billing-api.app.fintech.com`) |
| `paths.<key>` | Downstream path (e.g., `/api/v1/billing/periods`) |
| `paths.<key>.<method>.description` | Gateway-facing path (e.g., `/v1/billing/periods`) |
| `paths.<key>.<method>.summary` | Unique route name (e.g., `FMS-billing-periods`) |

The full gateway path is: `<workspace-prefix>` + `description`
Example: `/fms` + `/v1/billing/periods` = `/fms/v1/billing/periods`

### `plugins.json`

Plugins are parsed and stored but **not enforced** by the local proxy. Auth validation, API key checks, and header injection are intentionally bypassed for local development. The frontend's existing auth headers are forwarded as-is to the downstream.

### WebSocket support

Services with `wss://` hosts are automatically detected and proxied as WebSocket connections. HTTP fallback (for SignalR negotiate) is also handled.

### Path parameters

Parameterized paths like `/v1/invoice/{invoiceId}/download` are fully supported.

---

## workspaces.yaml Reference

```yaml
workspaces:
  - name: fms                        # Logical name (used for scoped overrides)
    prefix: /fms                     # URL prefix — must start with /
    services_dir: ../fms/services    # Path to the services directory

  - name: data-platform
    prefix: /data-platform
    services_dir: ../data-platform/services
```

Validation rules:
- `name` must be unique across workspaces
- `prefix` must be unique, must start with `/`
- `services_dir` must be set (existence is validated at load time)

---

## Hot Reload

When `--watch` is enabled, the proxy watches **all** workspace service directories for changes and automatically rebuilds the route table without restarting.

```
15:04:05 INF watching config directory for changes workspace=fms dir=../fms/services
15:04:05 INF watching config directory for changes workspace=data-platform dir=../data-platform/services
15:04:10 INF config file changed file=../fms/services/billing-apis/v1/service.json op=WRITE
15:04:10 INF reloading configuration…
15:04:10 INF configuration loaded workspaces=2 services=95 routes=1759
15:04:10 INF configuration reloaded successfully routes=1759
```

---

## Troubleshooting

### "connection refused" errors on specific routes

The downstream dev service is not reachable. Use `--override` to point those routes to a locally running instance.

### 404 on a route that should exist

Use `resolve` to check if the route is registered and what it maps to:
```bash
krakend-local-proxy resolve /fms/billing/v1/periods --workspaces ./workspaces.yaml
```

Or use `--dry-run` to see the full route table:
```bash
krakend-local-proxy --workspaces ./workspaces.yaml --dry-run | grep "billing/periods"
```

Or check the routes endpoint:
```bash
curl -s "http://localhost:8080/__proxy/routes?workspace=fms" | jq '.[] | select(.gateway_path | contains("billing"))'
```

### Auth errors from downstream

The proxy forwards all headers including `Authorization`. If your downstream requires a valid JWT, you need to provide it in the request.

### WebSocket not connecting

Ensure your SignalR client is connecting to `ws://localhost:8080` (not `wss://`). The proxy handles the WSS→WS downgrade automatically for local connections.

---

## Building & Testing

```bash
# Run all tests
make test

# Build binary for current platform
make build

# Build for Linux (for CI or Docker)
make build-linux

# Install to $GOPATH/bin
make install

# Run linter
make lint
```
