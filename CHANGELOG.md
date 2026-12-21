# Changelog

## Unreleased

### Stage 3: ingestion and metrics

- Metrics are accepted over Prometheus remote_write 1.0 (`/api/v1/write`) and OTLP (gRPC `:4317`, HTTP `:4318` and `/otlp/v1/metrics`). Tested with Prometheus, promtool, Grafana Alloy and the OpenTelemetry Collector.
- Every project has its own Prometheus TSDB; data of keys without a project goes to a separate storage of the organization. Idle storages are closed and opened again on demand.
- Ingest keys: issue, revoke, delete, last use. The `project` and `host` labels are set by the hub and can't be faked by a sender.
- Limits of active series for a project and an organization; retention per organization and per project, a shorter term has to be confirmed.
- PromQL over all projects a person may see: queries, labels, series, metadata and a catalog of metrics; `/api/v1/query` and `/api/v1/query_range` for API tokens.
- Metrics confirmed by the hub survive `kill -9`.
- Flags `--otlp-grpc-addr`, `--otlp-http-addr`, `--memory-limit`, `--metrics-addr`.
- The Metrics section, Sources → Ingest keys and Settings → Data work with the hub API; metrics have a 30-day period and a custom one.

### Stage 2: organizations, projects, roles, SSO

- Several organizations on one hub: create (also with a copy of the settings), rename, switch, leave, delete. Owners and administrators may create them.
- Members and invitations: roles, access to projects, disabling, removal, reset of the second factor. The last owner can't be lost.
- Custom roles and one table of rights in Go; the UI gets the same table from a generated file.
- Projects with their own members, roles and retention; deleting asks for the exact name.
- Sign-in through OpenID Connect and SAML 2.0: a role by groups, accounts created at the first sign-in, "SSO only" mode, a connection check and a test sign-in. Tested with Keycloak.
- An existing account of an owner or of a member of several organizations is connected to SSO only after its password is entered.
- Settings → General, Organizations, Users, Roles, SSO and the Projects section work with the hub API.

### Stage 1: key, setup wizard, sign-in

- Secrets are sealed with keys derived from `KAZAMI_SECRET_KEY`; the hub refuses to start with a wrong key, `rotate-key` re-seals everything.
- First-run wizard: setup code from the log, checks of mail, storage, SSO and AI providers, one atomic apply.
- Sign-in with a password and TOTP or recovery codes, sessions with a lifetime and an idle timeout, attempt limits.
- Invitations and password reset by link, with letters in three languages.
- Profile, preferences, notification settings, sessions; organization security rules, API tokens, audit log.
- API described in `api/openapi.json`, generated from the routes; UI types are generated from it.
- The UI works with the hub API; sections without an API yet show a placeholder. Mock data stays only in the demo build (`npm run build:demo`).
- Commands `setup-code`, `reset-owner`, `rotate-key`.

### Stage 0: skeleton

- `kazami-hub` binary with the `serve` and `version` commands; the UI is embedded into it.
- `KAZAMI_SECRET_KEY` and `KAZAMI_PUBLIC_URL` are checked at start; flags `--data-dir`, `--http-addr`, `--log-level`.
- Metadata database (SQLite, WAL) with migrations; a database from a newer version is refused.
- Data directory lock, supervisor for background services, clean stop on SIGTERM.
- `/healthz`, `/readyz`, JSON log, request ids, security headers.
- Container image, Makefile and CI.
