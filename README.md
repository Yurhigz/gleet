# Gleet

Gleet is a terminal user interface (TUI) written in Go for inspecting and filtering Elasticsearch Fleet Agents directly through the Elasticsearch API, without requiring Kibana.

## Features

- Direct connection to Elasticsearch 8.x and 9.x (cloud or on-premise).
- Flexible TLS configuration: system CA, custom CA certificate, mutual TLS (client certificate and key), or insecure mode (skip verification).
- Multiple authentication modes: Bearer token / API Key and Basic Auth.
- Connection profile management without storing secrets in cleartext (secrets are stored in the OS keyring or referenced via environment variables).
- Fleet Agent inspection from `.fleet-agents` and `.fleet-policies`:
  - Active/inactive status computed from `last_checkin` (default threshold: 1 hour, configurable).
  - Policy attachment (`policy_id`) and output type filtering.
  - Interactive search, filtering, periodic polling (5-10 minutes), and manual refresh.

## Prerequisites

- Go 1.26 or later
- Access to an Elasticsearch 8.x or 9.x cluster with Fleet indices (`.fleet-agents`, `.fleet-policies`) for live usage and integration tests

## Build and Test

Run unit tests (uses JSON fixtures and `httptest`, no live cluster required):

```bash
go test -race -v ./...
```

Run static checks:

```bash
go vet ./...
```

Build the binary:

```bash
go build -o gleet ./cmd/gleet
```

Run integration tests (requires Docker or a running Elasticsearch instance with Fleet configured):

```powershell
# Windows (starts the Docker stack if not already up, keeps containers running afterward)
.\scripts\test-integration.ps1
```

```bash
# Linux / macOS / CI
./scripts/test-integration.sh
```

The Docker stack in `deploy/docker/docker-compose.yml` provisions Elasticsearch, Kibana, Fleet Server, two agents enrolled on a default Elasticsearch output policy (`gleet-policy-es`), and one agent enrolled on a Logstash output policy (`gleet-policy-logstash`). To switch between Elasticsearch 8.x and 9.x, set `ELASTIC_VERSION` (see `deploy/docker/.env.example`).

## Project Structure

```text
.
├── .github/workflows/ci.yml   # CI pipeline (vet, unit tests, build, manual integration)
├── cmd/gleet/                 # Application entrypoint
├── docs/                      # Architecture and usage documentation
├── internal/                  # Application packages (config, elastic, fleet, tui)
├── CHANGELOG.md               # Release and change history
└── README.md
```
