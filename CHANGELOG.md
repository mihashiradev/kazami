# Changelog

## Unreleased

### Stage 0: skeleton

- `kazami-hub` binary with the `serve` and `version` commands; the UI is embedded into it.
- `KAZAMI_SECRET_KEY` and `KAZAMI_PUBLIC_URL` are checked at start; flags `--data-dir`, `--http-addr`, `--log-level`.
- Metadata database (SQLite, WAL) with migrations; a database from a newer version is refused.
- Data directory lock, supervisor for background services, clean stop on SIGTERM.
- `/healthz`, `/readyz`, JSON log, request ids, security headers.
- Container image, Makefile and CI.
