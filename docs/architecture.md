# Architecture

This document records the technical decisions made for Gleet and their rationale.

## 1. Dual User Interface: Fyne Desktop GUI and Bubble Tea TUI

Gleet launches a standalone desktop window powered by `fyne.io/fyne/v2` by default (`--gui`), and retains the terminal interface powered by `charmbracelet/bubbletea`, `charmbracelet/lipgloss`, and `charmbracelet/bubbles` (`--tui`).

- **Rationale**: Both UIs share the exact same UI-agnostic packages (`internal/config`, `internal/elastic`, `internal/fleet`). Fyne provides a native, cross-platform desktop window with selectable text, tables, and dialogs, while keeping headless unit testing possible via `fyne.io/fyne/v2/test`. Bubble Tea remains available for SSH/headless terminal workflows.
- **Note**: Fyne requires CGO (`CGO_ENABLED=1`) and platform C/GL headers (`gcc libgl1-mesa-dev xorg-dev` on Linux, MinGW-w64 GCC on Windows).

## 2. Direct Elasticsearch HTTP Client

Gleet uses Go's standard `net/http` and `crypto/tls` packages instead of the official `go-elasticsearch` SDK.

- **Rationale**: Gleet only queries a narrow subset of endpoints (`_search` on `.fleet-agents` and `.fleet-policies`, plus cluster info for connection verification). Using `net/http` directly avoids heavy transitive dependencies and gives explicit control over `tls.Config` (custom CA, mTLS, `InsecureSkipVerify`) and `Authorization` headers (`Bearer`, `ApiKey`, `Basic`).

## 3. Version Adaptation (8.x and 9.x)

The connection profile stores the target Elasticsearch major version (`8.x` or `9.x`).

- **Rationale**: Index schemas and query/header conventions can differ across major releases. Keeping version selection explicit in the connection profile allows `internal/elastic` to adapt index names, request parameters, and response decoding cleanly.

## 4. Direct Indices vs Kibana Fleet API

Gleet queries `.fleet-agents` and `.fleet-policies` directly on Elasticsearch rather than calling Kibana's `/api/fleet/*` endpoints.

- **Rationale**: The core goal of Gleet is to provide an Elasticsearch-only alternative when Kibana is unavailable, restricted, or undesired.
- **Active status rule**: `.fleet-agents` is a state index (one document per `agent_id` updated in place). An agent is considered active when `now - last_checkin <= 1h` (configurable), which is more reliable than relying solely on a boolean `active` field.

## 5. Profile and Secret Storage

Non-sensitive profile fields (`name`, `host`, `es_version`, `tls_mode`, certificate file paths, `auth_type`, `username`) are stored in a local JSON configuration file.

Secrets (tokens, API keys, passwords) are never written to disk in cleartext. They are stored in the operating system's native credential store (Windows Credential Manager, macOS Keychain, or Linux Secret Service) or resolved from environment variables (`env:VAR_NAME`).

## 6. Testing Strategy

- **Unit tests**: Run by default (`go test -race ./...`) using `net/http/httptest` and JSON fixtures in `testdata/`. Executed on every push and pull request in CI.
- **Integration tests**: Guarded by the `//go:build integration` build tag (`go test -tags=integration -race ./...`), intended for local Docker stacks (Elasticsearch, Kibana, Fleet Server) and manual CI runs.
