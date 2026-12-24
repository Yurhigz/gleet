# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Initial Go module (`gleet`) and `cmd/gleet` entrypoint.
- GitHub Actions CI workflow running `go vet`, unit tests (`-race`), build, and manual integration test job.
- Project documentation (`README.md`, `docs/architecture.md`) and changelog (`CHANGELOG.md`).
- Connection profile management (`internal/config`) supporting Elasticsearch 8.x/9.x, TLS modes (`system`, `custom_ca`, `mtls`, `insecure`), auth modes (`none`, `bearer`, `api_key`, `basic`), and secret resolution without cleartext storage (`keyring:` / `env:`).
- Automated Docker Fleet test stack (`deploy/docker/`) with Elasticsearch, Kibana, Fleet Server, and 3 agents across `elasticsearch` and `logstash` output policies.
- Integration test runner scripts (`scripts/test-integration.ps1`, `scripts/test-integration.sh`) with cluster-up detection and persistent containers, wired into GitHub Actions CI.
- Direct Elasticsearch HTTP/TLS client (`internal/elastic`) supporting system CA, custom CA, mTLS, insecure mode, Bearer/APIKey/Basic auth, `Ping`, and `Search`.
- Fleet domain service (`internal/fleet`) joining `.fleet-agents`, `.fleet-policies`, and `.fleet-outputs` with 1-hour `last_checkin` active evaluation, search, and output/policy filtering.
- Terminal UI (`internal/tui`) with connection profile form, agents list and detail inspector, live search, status/output/policy filters, periodic polling, and mouse-clickable refresh control.
- Elasticsearch Scroll API pagination (`SearchAll`) in `internal/elastic` and `internal/fleet` to support clusters with 10k-20k+ Fleet agents.
- Desktop GUI (`internal/gui`) built with Fyne (`fyne.io/fyne/v2`) as the default entrypoint, featuring connection profile management, Fleet agents table with detail inspector, live search, status/output/policy filters, manual refresh, and periodic polling. The legacy terminal UI remains accessible via `--tui`.
