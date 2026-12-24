# example.tfvars — fake values only. Copy to a gitignored *.tfvars and fill
# in real values, or pass them as GitHub environment variables / a tfvars
# file from the private data repository. Never commit real values here
# (infra/AGENTS.md, C-005).
#
# Lists every variable BOTH infra/envs/dev and infra/envs/prod declare
# with no default (T040) — a no-default variable missing from this file
# is a trap for the maintainer on day 6. Every other variable either
# root declares has a sensible, non-private default already (concurrency,
# throttling, retention, memory, timeout, schedule, budget thresholds,
# the Lambda Web Adapter layer ARN) — see each root's own variables.tf /
# variables_limits.tf for those; this file does not repeat them.
#
# One file for both roots: apply it against whichever environment you
# are initializing (-var-file=... per `terraform apply`/`plan`), with one
# exception noted below (hosted_zone_id, dev only).

# --- Identity --------------------------------------------------------------
environment = "dev" # or "prod"
aws_region  = "us-east-2"

# --- DNS --------------------------------------------------------------------
public_hostname = "example.invalid" # dev.example.invalid in dev, example.invalid in prod

# hosted_zone_id is declared ONLY in infra/envs/dev/variables.tf — prod
# creates the zone itself (infra/envs/prod/zone.tf) and needs no
# variable for it. Omit this line entirely when applying prod.
hosted_zone_id = "Z1D633PJN98FT9"

# --- Cost -------------------------------------------------------------------
alert_email = "alerts@example.invalid"

# --- Database (Neon, infra/modules/data) ------------------------------------
neon_project_id  = "example-project-00000000"
neon_branch_id   = "example-branch-00000000"
neon_endpoint_id = "example-endpoint-00000000"

# --- Deploy (infra/modules/deploy-identity) ----------------------------------
github_repository = "example-owner/example-repo"

# --- Settings refresh (infra/modules/api) -----------------------------------
settings_repo = "example-owner/example-settings"
settings_ref  = "main"

# --- Tracing and SLOs (infra/modules/slo; all optional, all off by default) --
# Off until the maintainer approves the cost in infra/COSTS.md. The three
# thresholds are provisional: set them from 14 days of data (docs/SLO.md).
tracing_enabled           = false
trace_monthly_cap         = 40000 # at most 40000 a month per environment (infra/COSTS.md)
slo_alarms_enabled        = false
slo_ingest_max_duration_s = 3600
slo_list_new_jobs_p95_ms  = 2000
slo_sources_failed_pct    = 25
