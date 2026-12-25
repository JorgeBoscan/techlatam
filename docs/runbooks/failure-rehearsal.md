# Dev failure rehearsal

A rehearsal in **dev only**, run by the maintainer: break one source adapter through settings, then trigger the kill switch (the paused flag), and record how long it takes to detect, mitigate and recover each. It is written and ready; it has **not** been run (PRD §12.2 item 11). Afterwards the maintainer writes the postmortem (last section).

Never run it in prod. It uses the settings the maintainer already keeps in the private settings repository; nothing from it is copied into this repository, and none of its values belong in the postmortem.

## Before you start

1. **Switch on in dev** (a Terraform apply by the maintainer; the cost is in `infra/COSTS.md`): `tracing_enabled` in dev's tfvars. Dev has no SLO alarms or metrics (its root refuses `slo_alarms_enabled`), so the rehearsal checks the **log lines the metric filters match** (`mcp tool call`, `ingest run finished`) in dev's log groups. Each prod alarm is proven once with `aws cloudwatch set-alarm-state` (run by the maintainer, never part of this rehearsal). Confirm `/healthz` shows the new version.
2. **The alerts email subscription is confirmed**, or no alarm email will arrive.
3. **Which settings ref does dev read?** It is dev's `SETTINGS_REF` (Terraform `settings_ref`, default `main`). If prod reads the same ref, a broken setting is one prod refresh away from prod: use a throwaway branch and point dev's `settings_ref` at it first (another apply), or do not refresh prod until you have reverted.
4. **Re-run waiting time.** A source can be re-run only after `admin.source_rerun_cooldown_hours` (settings `global.yaml`, `admin` block; 6 by default, 0 = no wait). Set it to 0 in the same dev settings change if the source was re-run recently.
5. **How you will refresh settings.** Primary: the admin Overview's **Refresh configuration** button, from an admin session whose second factor is verified. Press it and confirm; the success line reads "Settings activated" (a new set is now active) or "Already active" (the repository held the same content). A refresh less than 60 seconds after the last one, by anyone, answers "Try again in a minute"; wait and press again. A 422 lists every file, path and rule that failed and leaves the old settings active. Fallback: `admin refresh-config` from the maintainer's machine, pointed at dev's database and settings repository (`DATABASE_URL`, `SETTINGS_REPO`, `SETTINGS_REF` and `SETTINGS_TOKEN` or `SETTINGS_TOKEN_PARAM`, as `cmd/admin/refresh.go` documents). Either way the refresh is audited and the new set becomes active at once; a warm function may take up to a minute to notice.
6. **Note the clock.** Use UTC and write every time to the second in the tables below.

## Scenario A: a broken source adapter, through settings

**What breaks and how.** A source's requests are allowed only to the host named in its site file (`settings/sites/<site>.yaml`, field `host`); the adapter itself calls a fixed address. Changing the host of one **single-board source** (for example the `jobicy` or `remoteok` site file) to a hostname the adapter never uses, such as `broken.example.invalid`, makes every call of that source refuse before any network traffic (`host ... is not one of its configured hosts`). The source then has a failure and no success: outcome `failed`. A bad company slug on an ATS source is **not** a good break: that company fails, the rest succeed, and the source is only `partial`, which does not count as failed.

1. Start the clock. Record the **start time** in the table.
2. In the dev settings ref, change that one site file's `host` to `broken.example.invalid`. Optionally set `admin.source_rerun_cooldown_hours: 0` in `global.yaml`. Commit it on the ref dev reads.
3. Refresh dev's settings (precondition 5). The new host passes the schema.
4. Run the source now: in the admin area open Sources, choose the source, **Re-run** and confirm (this is `POST /v1/admin/sources/{source}/rerun`; it answers 202 and the run begins within the hour at most, normally within a minute or two). A 409 means cooldown, already running or disabled; the page says which.

**What to observe** (write down the time of each and where you saw it first):

- **Trace:** with tracing on, one trace for the run, a task span for that source tagged `outcome=failed`.
- **Log:** in the ingest log group, a line `ingest run finished` with `sources_total` 1 and `sources_failed_pct` 100. A one-source re-run always reads this way when its source is broken. That is expected here, and it is why the sources-failing alarm can fire on a re-run. The scheduled full run with the same break would read about one source in N, which stays under the provisional 25 percent threshold when N is more than 4.
- **Alarm and email:** the existing `<prefix>-ingest-errors` alarm (the run ends with an error when a source failed). Dev has no SLO alarm: the log line above, which the prod `<prefix>-slo-sources-failed` filter matches (100 is above the provisional 25), is what proves the SLO side. Expect a few minutes of CloudWatch delay.
- **Admin Sources page:** the source's last run shows the failure, and its failure list (`GET /v1/admin/sources/{source}/failures`, opened from the row) names it.
- **Log line:** the `ingest run finished` line in dev's ingest log group shows `sources_failed_pct` 100.

**Detected at:** the first of the above that told you, and by what (log line, trace, Sources page).

**Mitigation.** Revert the `host` change in the settings ref, refresh settings (precondition 5), re-run the source. **Mitigated at:** the time the refresh finishes.

**Recovery.** The re-run (or the next scheduled run) ends with the source `ok`: a trace with `outcome=ok`, an `ingest run finished` line with `sources_failed_pct` 0, the Sources page clean. **Recovered at:** the time of that clean line. The `ingest-errors` alarm email may be slower to return to OK; record that time as a separate row, not as the recovery.

| Scenario A | Time (UTC) | Evidence |
|---|---|---|
| Start (settings change committed) | | |
| Detected at | | |
| Mitigated at | | |
| Recovered at | | |
| Alarm back to OK (trailing) | | |

Derived, in minutes: time to detect = detected minus start; time to mitigate = mitigated minus detected; time to recover = recovered minus mitigated.

## Scenario B: the kill switch, through the paused flag

**What it is.** The flag is `paused: true` in the settings `global.yaml` (default `false`). The API and the MCP server read it from the active settings, cached for at most a minute, so setting it is a settings change plus a refresh. There is no other switch (no concurrency drop, no automatic trip from a budget alert; ARCHITECTURE §16). The settings refresh is on the pause allowlist, so it clears the pause.

1. Record the **start time**. In the dev settings ref set `paused: true`, commit, and refresh dev's settings (precondition 5). Wait up to a minute.

**What to observe:**

- **Website:** a signed-in page shows the **maintenance page**, with a header that offers only working options.
- **API:** every route outside the allowlist answers `503` with code `service_paused` and a `Retry-After`, for a user and an admin alike. Check one, for example `GET /v1/jobs`. `GET /healthz` still answers.
- **MCP:** every request answers 503, with no allowlist. No `mcp tool call` line is written while paused, because the request is refused before the tool runs; the latency SLO sees no calls.
- **Data rights still work (PRD §11):** in dev, open Settings, the Privacy center, the data export (`GET /v1/me/export`) and account deletion (`DELETE /v1/me`; use a test account). Each must answer normally.
- **Admin:** the settings refresh, the metrics view (it shows the paused state) and the Sources list work; a source **re-run is refused** while paused, because a pause stops collection.

**Detected at:** when you saw it (the maintenance page, a 503). There is no alarm for a deliberate pause; note that, and what you would want one to say.

**Mitigation and recovery.** Set `paused: false` (or remove the line), commit, refresh. **Mitigated at:** the refresh finishes. **Recovered at:** the first normal answer from a route that was 503: the website loads, an MCP call returns jobs, `list_new_jobs` writes its line again. Verify all three, within a minute of the refresh.

| Scenario B | Time (UTC) | Evidence |
|---|---|---|
| Start (pause set, refreshed) | | |
| Detected at | | |
| Mitigated at | | |
| Recovered at | | |

Derived: times to detect, mitigate and recover, as in Scenario A.

## After the rehearsal

Write the postmortem from `docs/postmortems/TEMPLATE.md` and commit it as `docs/postmortems/YYYY-MM-DD-dev-rehearsal.md`. One postmortem may cover both scenarios (one timeline per scenario). Put no CV text, contact details, user identifiers or private settings values in it. Then switch off what the rehearsal needed and the maintainer no longer wants running (`infra/COSTS.md`).
