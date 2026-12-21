# Changelog

## Unreleased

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
