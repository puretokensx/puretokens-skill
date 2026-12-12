# Unified Switch Connection Contract (v1)

This contract defines the single per-host connection file read in memory by `puretokens-api` (and intended to be written by Pure Tokens Switch on **Apply** in a future release), replacing fragile per-client configuration parsing over time.

> **Rollout status (Skill 1.0.7)**: The `puretokens-api` 1.0.7 executor already reads `~/.puretokens/connections/<host-id>.json` (POSIX) / `%LOCALAPPDATA%\puretokens\connections\<host-id>.json` (Windows) as a fallback and lets users manage it locally via `puretokens-api auth set|status|clear --host <host-id>`. Pure Tokens Switch has **not yet** shipped automatic writing of this unified file—Switch currently continues to write each host's native configuration plus Claude Desktop's `puretokens-skills-connection.json`, and automatic Switch writer support will follow in a later Switch release.

## File location

- **macOS / Linux**: `~/.puretokens/connections/<host-id>.json` (or `$PURETOKENS_HOME/connections/<host-id>.json` when `PURETOKENS_HOME` is an absolute path without `..`)
- **Windows**: `%LOCALAPPDATA%\puretokens\connections\<host-id>.json` (or `%PURETOKENS_HOME%\connections\<host-id>.json` when absolute)

Each host has its own file named strictly by its registered host ID (for example `codex.json`, `claude-desktop.json`, `deepseek-harness.json`, `zcode.json`, `opencode.json`).

## File permissions and atomic writes

- Writers (`puretokens-api auth set` today, and Switch when automatic writing lands) create the `connections` directory with private permissions (`0700` on POSIX, current-user-only ACL on Windows).
- Writers write to a temporary file in the same directory with `0600` (POSIX) / owner-only ACL (Windows), then atomically rename it into place.
- Symlinks, hard links (`nlink > 1`), world/group-readable files, and files larger than 64 KiB are rejected fail-closed by `puretokens-api`.
- When clearing or switching a host away from Pure Tokens (`puretokens-api auth clear` today, or Switch disconnect in a future release), `<host-id>.json` is removed so stale keys are never reused.

## JSON schema (v1)

```json
{
  "schema": 1,
  "host": "codex",
  "origin": "https://api.puretokensx.com/v1",
  "api_key": "<bearer-key>",
  "connection_id": "<random-connection-id>",
  "updated_at": "2026-11-29T00:00:00Z"
}
```

- `schema`: required integer `1`.
- `host`: required exact host ID; must match the `--host` bound by the caller.
- `origin`: required Pure Tokens API origin (`https://api.puretokensx.com` or `/v1`). Non-Pure-Tokens origins fail closed.
- `api_key`: required Bearer credential, kept in memory only and zeroed after reading.
- `connection_id`: optional opaque random identifier for task-record connection binding (not an account ID or credential hash).
- `updated_at`: optional RFC 3339 timestamp.
- Unknown fields are rejected.

## Resolution priority and compatibility (Switch, CC Switch & manual setups)

1. `puretokens-api` reads the bound host's **own effective configuration file first** (covering manual configuration edits, CC Switch, and Pure Tokens Switch standard Apply). If the host's active configuration targets a non-Pure-Tokens provider or has an ambiguity/format error, execution stops fail-closed and **never** falls back to a stale unified file.
2. When the host has **no readable native configuration record or no host-specific adapter** (for example mapped-mode desktop hosts, unconfigured standalone hosts, or newly added clients), `puretokens-api` checks the exact unified file for `--host`.
3. If the unified file **exists and passes all checks**, its key is used directly in memory. If it **exists but is malformed, mismatched, or insecure**, execution stops fail-closed.

## Local terminal credential management (for manual & CC Switch users)

Users who do not use Pure Tokens Switch can manage their own per-host unified connection file directly from a local terminal (never via chat prompts or CLI flags, and never handled by an Agent):

- `puretokens-api auth set --host <host-id>` — reads one API key line from `stdin` and writes `~/.puretokens/connections/<host-id>.json` atomically with `0600` permissions (never echoing the key).
- `puretokens-api auth status --host <host-id>` — checks whether a valid unified connection file exists for `<host-id>` and lists any configured model-scoped profiles (`scoped_profiles`, without keys).
- `puretokens-api auth clear --host <host-id>` — removes `<host-id>.json`.

## Model-scoped supplementary keys (`<host-id>.d/<profile>.json`)

Users who keep their host's primary connection unchanged (or use a single-group host client) can bind dedicated Pure Tokens API keys for specific model groups under `~/.puretokens/connections/<host-id>.d/<profile>.json` (POSIX `0700` dir, `0600` file; `%LOCALAPPDATA%\puretokens\connections\<host-id>.d\<profile>.json` on Windows):

- **Set / update**: `puretokens-api auth set --host <host-id> --name <profile> --models <model1,model2,prefix*>` (reads key from `stdin`, `profile` matches `^[a-z0-9][a-z0-9_-]{0,31}$`, max 32 profiles per host and 32 patterns per profile; bare `*` is forbidden).
- **Inspect / clear**: `puretokens-api auth status --host <host-id> [--name <profile>]` and `puretokens-api auth clear --host <host-id> --name <profile>` (removing `<profile>.json` never touches the host primary connection).
- **Deterministic routing (no multi-key probing)**: When executing a model-targeted request (`image`, `video`, `image-batch`, `audio`, `evaluate`, `embedding`, `rerank`), exact model matches take precedence over the longest `prefix*` wildcard. Ties fail closed with `active_connection_ambiguous`, and invalid/insecure profile files fail closed. Non-matching models fall through cleanly to the host's primary adapter/unified connection. Asynchronous task records lock continuation (`resume`/`content`/`redeliver`) to the submitted `auth_profile` and `connection_id` (`task_connection_changed` on mismatch).
