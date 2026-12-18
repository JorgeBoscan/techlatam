# Load test

`make load` runs a [k6](https://k6.io) script (`loadtest/`) against the local stack, in the `grafana/k6` Docker image pinned by digest in the Makefile. Nothing is installed on the host. It is run by hand: it is not part of `make test` or CI. It exits non-zero when a threshold fails: a missing 429, a p95 over its bound, or an error rate over 1%.

**Local numbers are not AWS numbers.** They come from one laptop talking to itself through Docker.

## Local results

Run on 2026-12-18: Apple M4 Pro (12 cores), macOS 27.2, Docker 29.8.0 (Docker Desktop), Postgres in Docker, API and MCP server from `go run` (v1.12.0, `AUTH_MODE=dev`). The run takes about 66 s.

| Scenario | What it sends | Rate | p50 | p95 | p95 bound |
|---|---|---|---|---|---|
| `public_reads` | `GET /healthz`, `GET /.well-known/oauth-authorization-server` | 50 req/s for 30 s | 1.1 ms | 3.6 ms | 50 ms |
| `mcp_list_new_jobs` | MCP `list_new_jobs` (limit 10), one personal token | 10 req/s for 30 s | 21.9 ms | 28.1 ms | 250 ms |

Bounds are at least 3x the measured p95 so a slower laptop does not flake. A failed check rate over 1% also fails these two scenarios.

## The 429s that exist today

Each limit scenario is one client sending the limit + 5 requests. The run fails unless at least one 429 has exactly the designed shape; a 429 in any other shape fails a check and is not counted.

| Route | Limit (setting, default) | What came back |
|---|---|---|
| `GET /v1/admin/users/suggest` | `ADMIN_SUGGEST_PER_MINUTE`, 30 | 30 x 200, then 429 `error.code: rate_limited` with an integer `Retry-After` >= 1 |
| `POST /v1/me/added-jobs` | `ADDED_JOBS_DAILY_LIMIT`, 10 a day | 10 x 201, then 429 `daily_limit_reached` with `error.next_allowed_at`; `total_limit_reached` also passes. No `Retry-After`, by design |
| `POST /v1/oauth/register` | `OAUTH_REGISTRATIONS_PER_HOUR`, 100 an hour | 100 x 201, then 429 `{"error":"temporarily_unavailable"}`. No `Retry-After`, by design |

Counters are per day or per hour in the database, so a second run soon after the first sees the 429 straight away. That still passes.

## The gap

**The per-token and per-user rate limits are not built.** `LimitsMiddleware` is a pass-through and the MCP server has no limiter: 200 `list_new_jobs` calls on one token and 300 `GET /v1/me` calls as one user all answered 200. Their two scenarios, `pending_per_token_mcp` and `pending_per_user_api`, are written but skipped (the run logs why). `make load ENABLE_PENDING_LIMITS=1` runs them and fails on their two thresholds until the limits mission builds the limits; that failure shows they are wired.

## Reproduce

1. `make up`.
2. `export ADMIN_TOTP_KEY="$(openssl rand -base64 32)"`, then `make run-api ADMIN_TOTP_KEY="$ADMIN_TOTP_KEY"` and `make run-mcp`. `ADMIN_TOTP_KEY` is empty in `.env`; keep the same key for the API's life. It is a local, random key (it still shows in `ps` through make).
3. `make load`.

Notes:
- Limit settings read from `.env` override the shell, so to change one for the API pass it on the make line, `make run-api ADMIN_SUGGEST_PER_MINUTE=600 ...`. The run reads the same names (from `.env` or the make line) to size each limit scenario.
- Setup creates a personal token for `dev-user` and revokes it at the end, sets a small profile through MCP `set_profile`, and enrols and confirms `dev-admin`'s second factor with a code computed in the script. Teardown revokes the token. The API has no route that deletes added jobs, so each run leaves up to 10 added jobs a day on `dev-user` (200 in total, after which the scenario gets `total_limit_reached`), the profile `set_profile` wrote, and the OAuth clients it registered (up to 100 an hour).
- The k6 container reaches the host as `host.docker.internal`; when `MCP_URL` points at `host.docker.internal` (the local default) the MCP requests send `Host: localhost`, which is all the local MCP server accepts; any other `MCP_URL` gets its own Host. On Linux the `--add-host` in the make target provides the name, and the servers must listen beyond loopback.
- **Reset the admin second factor.** A confirmed secret is shown once, so after the 12-hour session ends the run cannot verify `dev-admin` again and stops with a message. Reset it with the audited command `go run ./cmd/admin reset-totp dev-admin@example.test` (needs `DATABASE_URL`).
- The shared local database was migrated for this mission; `make up` migrates it.

## Deployed dev (not run)

Written for later; not run by the mission that wrote it. Dev needs its own admin and a real sign-in bearer for each of the two users, and the admin must already have passed the second factor in that session (the script cannot enrol a real admin):

```
make load API_URL=https://api.<dev host> MCP_URL=https://mcp.<dev host>/mcp USER_BEARER=<user session token> ADMIN_BEARER=<admin session token>
```

`<dev host>` is the dev environment's `public_hostname`. Also on dev, API Gateway throttling answers 429 before the application does, so the limit scenarios there may count the gateway's 429s, which have a different shape and fail the check. Never run it against prod.
