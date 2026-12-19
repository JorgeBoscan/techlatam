# Load test

`make load` runs a [k6](https://k6.io) script (`loadtest/`) against the local stack, in the `grafana/k6` Docker image pinned by digest in the Makefile. Nothing is installed on the host. It is run by hand: it is not part of `make test` or CI. It exits non-zero when a threshold fails: a missing 429 or rate-limited tool error, a p95 over its bound, or an error rate over 1%.

**Local numbers are not AWS numbers.** They come from one laptop talking to itself through Docker.

## Local results

Run on 2026-12-18: Apple M4 Pro (12 cores), macOS 27.2, Docker 29.8.0 (Docker Desktop), Postgres in Docker, API and MCP server built from the v1.14.0 code (`AUTH_MODE=dev`) on a freshly migrated database with the sample settings and no jobs. The run takes about 110 to 135 s: the two limit scenarios for one caller start at 65 s and 80 s, and the teardown waits out the API minute they use up.

| Scenario | What it sends | Rate | p50 | p95 | p95 bound |
|---|---|---|---|---|---|
| `public_reads` | `GET /healthz`, `GET /.well-known/oauth-authorization-server` | 50 req/s for 30 s | 1.1 ms | 3.5 ms | 50 ms |
| `mcp_list_new_jobs` | MCP `list_new_jobs` (limit 10), spread over a pool of 12 personal tokens | 10 req/s for 30 s | 8.1 ms | 10.0 ms | 250 ms |

Bounds are at least 3x the measured p95 so a slower laptop does not flake. A failed check rate over 1% also fails these two scenarios. The MCP numbers are lower than the v1.12.0 run (21.9 ms and 28.1 ms) only because this database holds no jobs, so every answer is an empty list; the v1.14.0 limiter adds one indexed statement per tool call, a fraction of a millisecond locally.

**The token pool.** The per-token limits would stop one token long before this scenario finished, so setup creates a pool of personal tokens for `dev-user` and the scenario sends its calls round-robin; teardown revokes them. The pool is sized so no token passes half of its limits: the scenario sends 10 req/s x 30 s = 300 calls with `limit` 10, so at most 3000 jobs, and with 60 calls an hour and 500 jobs a day the pool is ceil(max(300 / (60 / 2), 3000 / (500 / 2))) = 12 tokens. The script reads `MCP_CALLS_PER_HOUR` and `MCP_JOBS_PER_DAY` to size it when the server runs with other limits.

## The 429s

The first three limit scenarios are one client sending the limit + 5 requests; the two per-caller ones send a fixed volume well past the default limit (200 and 300 calls). The run fails unless at least one 429 (or rate-limited tool error) has exactly the designed shape; one in any other shape fails a check and is not counted.

| Route | Limit (setting, default) | What came back |
|---|---|---|
| `GET /v1/admin/users/suggest` | `ADMIN_SUGGEST_PER_MINUTE`, 30 | 30 x 200, then 429 `error.code: rate_limited` with an integer `Retry-After` >= 1 |
| `POST /v1/me/added-jobs` | `ADDED_JOBS_DAILY_LIMIT`, 10 a day | 10 x 201, then 429 `daily_limit_reached` with `error.next_allowed_at`; `total_limit_reached` also passes. No `Retry-After`, by design |
| `POST /v1/oauth/register` | `OAUTH_REGISTRATIONS_PER_HOUR`, 100 an hour | 100 x 201, then 429 `{"error":"temporarily_unavailable"}`. No `Retry-After`, by design |
| MCP `list_new_jobs` as one token (`per_token_mcp`) | `MCP_CALLS_PER_HOUR`, 60 an hour per token | 200 calls: 60 answers, then 140 x a 200 whose result is the tool error `rate_limited: ...` (`isError`, and `structuredContent.error.code` `rate_limited`). It is not an HTTP 429 |
| `GET /v1/me` as one user (`per_user_api`) | `API_CALLS_PER_MINUTE`, 120 a minute per user | 300 calls: the user's calls in the clock minute up to 120 answer 200 (some are used by earlier scenarios), then 195 x 429 `error.code: rate_limited` with an integer `Retry-After` >= 1 |

`MCP_JOBS_PER_DAY` (500 jobs per token per day, the answer cut at the cap) is proved by the Go tests (`internal/mcpserver`, `internal/ratelimit`): the local database holds no jobs, so no load scenario returns any.

`per_user_api` starts at 80 s, after `limit_added_jobs_daily` is done, because both call as `dev-user` and a 429 from the per-minute limit would fail that scenario's check. Setup and teardown wait out a 429 (`Retry-After`) on the token calls, so two runs in a row work. Admin calls (`dev-admin`) are exempt from these limits.

Counters are per day or per hour in the database, so a second run soon after the first sees the 429 straight away. That still passes.

## It fails when a limit is raised

The two per-caller scenarios send a fixed volume (200 and 300 calls), so they fail when the server runs with a limit at or above it. Checked on 2026-12-18: with the MCP server started with `MCP_CALLS_PER_HOUR=1000`, `make load` ended with `thresholds on metrics 'shaped_429_per_token_mcp' have been crossed` and exit code 2 (count 0); with the default 60 it passes.

## Reproduce

1. `make up`.
2. `make run-api` and `make run-mcp`. `.env.example` carries a fake, local-only `ADMIN_TOTP_KEY`, so a fresh `.env` copied from it starts the API; keep the same key for the API's life (a different key makes the enrolled admin enrol again).
3. `make load`. The token pool belongs to one user, so start the MCP server with the per-user limits raised above the pool's volume (`make run-mcp MCP_CALLS_PER_HOUR_PER_USER=100000 MCP_JOBS_PER_DAY_PER_USER=1000000`); at the default 60 and 500 per user the pool scenario is refused after 60 calls whatever the pool's size. Setup checks this first: before the first scenario it sends the per-token hourly limit plus one (61 with the default of 60) `list_new_jobs` calls with `limit` 1, alternating over the first two pool tokens, so neither reaches its own limit; if any answer is the `rate_limited` tool error the run stops at once (and it stops too if a call gets no HTTP 200 at all, an MCP server that is down for one; the calls come before `set_profile`, so a tool error such as a missing profile is fine, only the limiter's answer counts) with a message that names the per-user limits and the command above. The server accepts at most 1000000 for either per-user limit (`internal/config`), which is enough here; an earlier version of this step said 10000000, which the server refuses at start. The probe costs 61 of the user's hourly calls and adds a few seconds to setup, so the run time is unchanged. It does not catch a partial raise (above 61, below the run's volume). The per-token scenario is unchanged (its token limit and the user's are both 60, and the token's is named first).

Notes:
- Limit settings read from `.env` override the shell, so to change one for the API pass it on the make line, `make run-api ADMIN_SUGGEST_PER_MINUTE=600 ...`. The run reads the same names (from `.env` or the make line) to size each limit scenario, and `MCP_CALLS_PER_HOUR` and `MCP_JOBS_PER_DAY` to size the token pool.
- Setup creates the pool of personal tokens and one more for `per_token_mcp` for `dev-user`, sets a small profile through MCP `set_profile`, and enrols and confirms `dev-admin`'s second factor with a code computed in the script. Teardown revokes the tokens. The API has no route that deletes added jobs, so each run leaves up to 10 added jobs a day on `dev-user` (200 in total, after which the scenario gets `total_limit_reached`), the profile `set_profile` wrote, and the OAuth clients it registered (up to 100 an hour).
- The k6 container reaches the host as `host.docker.internal`; when `MCP_URL` points at `host.docker.internal` (the local default) the MCP requests send `Host: localhost`, which is all the local MCP server accepts; any other `MCP_URL` gets its own Host. On Linux the `--add-host` in the make target provides the name, and the servers must listen beyond loopback.
- **Reset the admin second factor.** A confirmed secret is shown once, so after the 12-hour session ends the run cannot verify `dev-admin` again and stops with a message. Reset it with the audited command `go run ./cmd/admin reset-totp dev-admin@example.test` (needs `DATABASE_URL`).
- The shared local database was migrated for this mission; `make up` migrates it.

## Deployed dev (not run)

Written for later; not run by the mission that wrote it. Dev needs its own admin and a real sign-in bearer for each of the two users, and the admin must already have passed the second factor in that session (the script cannot enrol a real admin):

```
make load API_URL=https://api.<dev host> MCP_URL=https://mcp.<dev host>/mcp USER_BEARER=<user session token> ADMIN_BEARER=<admin session token>
```

`<dev host>` is the dev environment's `public_hostname`. Also on dev, API Gateway throttling answers 429 before the application does, so the limit scenarios there may count the gateway's 429s, which have a different shape and fail the check. Never run it against prod.
