# modules.tf — six of the eight modules, wired with dev's values
# (T037); "site" and "deploy-identity" live in modules_site.tf, split
# out once this file reached NFR-008's 200-line ceiling.
#
# Fixed order, mirrored exactly in envs/prod (parity-check.sh enforces
# it): data, auth, cost, api, ingest, slo, site, deploy-identity. Every
# inter-module value below is a reference to another module's output —
# never a literal duplicated in two places.

module "data" {
  source = "../../modules/data"

  name_prefix      = local.name_prefix
  tags             = local.tags
  env              = var.environment
  neon_project_id  = var.neon_project_id
  neon_branch_name = var.neon_branch_name
  neon_branch_id   = var.neon_branch_id
  neon_endpoint_id = var.neon_endpoint_id
}

# C-009 / constraint 2: the aliased us_east_1 provider is passed here and
# to "site" below — nowhere else. Both declare configuration_aliases for
# it (Cognito's and CloudFront's certificates must be issued there).
module "auth" {
  source = "../../modules/auth"
  providers = {
    aws           = aws
    aws.us_east_1 = aws.us_east_1
  }

  name_prefix     = local.name_prefix
  tags            = local.tags
  env             = var.environment
  region          = var.aws_region
  public_hostname = var.public_hostname

  # Dev keeps Cognito's free prefix domain (research R5); only prod pays
  # for the custom-domain certificate overhead.
  custom_domain_name = null

  # Same input as prod (parity); dev has no custom domain, so it only adds
  # an ordering edge here (modules/auth/domain.tf).
  parent_domain_ready = module.site.apex_record_fqdn
}

module "cost" {
  source = "../../modules/cost"

  name_prefix       = local.name_prefix
  tags              = local.tags
  budget_thresholds = var.budget_thresholds
  alert_email       = var.alert_email
}

module "api" {
  source = "../../modules/api"

  name_prefix            = local.name_prefix
  tags                   = local.tags
  web_adapter_layer_arn  = var.web_adapter_layer_arn
  throttling_rate_limit  = var.throttling_rate_limit
  throttling_burst_limit = var.throttling_burst_limit

  countries_route_throttling_rate_limit  = var.countries_route_throttling_rate_limit
  countries_route_throttling_burst_limit = var.countries_route_throttling_burst_limit
  coverage_route_throttling_rate_limit   = var.coverage_route_throttling_rate_limit
  coverage_route_throttling_burst_limit  = var.coverage_route_throttling_burst_limit

  api_domain_name                    = local.api_domain_name
  api_memory_size                    = var.api_memory_size
  api_timeout                        = var.api_timeout
  api_reserved_concurrent_executions = var.api_reserved_concurrent_executions
  api_log_retention_in_days          = var.log_retention_in_days
  # Constraint 4: the pooled parameter only — never database_url_direct_parameter_arn.
  # Plus the AI subject key, and the model provider key only where var.ai_provider_key_enabled (dev; prod until v1-01).
  api_parameter_arns = concat(
    [module.data.database_url_parameter_arn, module.data.ai_subject_key_secret_parameter_arn],
    var.ai_provider_key_enabled ? [module.data.model_provider_api_key_parameter_arn] : [],
    [module.data.admin_totp_key_parameter_arn],
  )
  # DATABASE_URL_PARAMETER is that same pooled ARN: the API reads its value
  # itself at start-up. Terraform never reads it, and no Lambda setting holds
  # a connection string.
  api_environment_variables = {
    LOG_LEVEL              = "info"
    DATABASE_URL_PARAMETER = module.data.database_url_parameter_arn
    # Public addresses (no trailing slash): the website origin is the CORS origin below, the API and MCP custom domains.
    SITE_URL = "https://${var.public_hostname}"
    API_URL  = "https://${local.api_domain_name}"
    MCP_URL  = "https://${local.mcp_domain_name}/mcp"
    # Always "aws" on Lambda: the API refuses "dev" there, and pinning it
    # here is the second defence. Pool and client ids are not secrets.
    AUTH_MODE             = "aws"
    COGNITO_USER_POOL_ID  = module.auth.user_pool_id
    COGNITO_APP_CLIENT_ID = module.auth.app_client_id
    # The account-deletion tombstone must outlive the ID token, so it follows the pool client's lifetime.
    ID_TOKEN_TTL_MINUTES = tostring(module.auth.id_token_validity_minutes)
    # Profile limits (cmd/api requiredSettings): cooldown 1-365 days, correction window 0-168 hours.
    PROFILE_CV_COOLDOWN_DAYS        = tostring(var.profile_cv_cooldown_days)
    PROFILE_CORRECTION_WINDOW_HOURS = tostring(var.profile_correction_window_hours)
    # Admin overview (v0-21): the AWS spend limits are the two budget thresholds, so they cannot drift from
    # the alerts; the AI budget is the global monthly cap every AI call checks (ARCHITECTURE §16).
    COST_CEILING_USD = tostring(max(var.budget_thresholds...))
    COST_ALERT_USD   = tostring(min(var.budget_thresholds...))
    # The ingest function's own time limit: the overview calls a source row that never finished past it "interrupted".
    INGEST_TIMEOUT_SECONDS = tostring(var.ingest_timeout)
    # The daily site-summary job's schedule, from the variable that schedules it: the Usage page shows when it runs (v1-47).
    SITE_SUMMARY_SCHEDULE = var.sitestats_schedule_expression
    # The api function's own timeout: the CV route's write deadline and the CV read's budget derive from it (v1-06).
    API_TIMEOUT_SECONDS   = tostring(var.api_timeout)
    AI_MONTHLY_BUDGET_USD = tostring(var.ai_monthly_budget_usd)
    # AI secrets by parameter ARN, like the database: the app reads the value itself, none is set here. Empty = no AI key.
    AI_SUBJECT_KEY_SECRET_PARAMETER = module.data.ai_subject_key_secret_parameter_arn
    AI_PROVIDER_API_KEY_PARAMETER   = var.ai_provider_key_enabled ? module.data.model_provider_api_key_parameter_arn : ""
    # The admin second factor's sealing key, by parameter ARN like the secrets above. The API does not start without it.
    ADMIN_TOTP_KEY_PARAMETER = module.data.admin_totp_key_parameter_arn
  }

  # This month's AWS spend is read from the ceiling budget (DescribeBudget, read-only; AGENTS.md exception 4).
  budget_name = module.cost.spend_budget_name

  mcp_domain_name                    = local.mcp_domain_name
  mcp_memory_size                    = var.mcp_memory_size
  mcp_timeout                        = var.mcp_timeout
  mcp_reserved_concurrent_executions = var.mcp_reserved_concurrent_executions
  mcp_log_retention_in_days          = var.log_retention_in_days
  # MCP opens a Postgres pool since v0-04, so it reads the same pooled
  # parameter as the API and nothing else (never the direct one).
  mcp_parameter_arns = [module.data.database_url_parameter_arn]
  # MCP_URL is the public address: the server reads only its hostname.
  mcp_environment_variables = {
    AUTH_MODE              = "aws"
    MCP_URL                = "https://${local.mcp_domain_name}/mcp"
    API_URL                = "https://${local.api_domain_name}"
    DATABASE_URL_PARAMETER = module.data.database_url_parameter_arn
    # Same profile limits as the API (cmd/mcp requiredSettings).
    PROFILE_CV_COOLDOWN_DAYS        = tostring(var.profile_cv_cooldown_days)
    PROFILE_CORRECTION_WINDOW_HOURS = tostring(var.profile_correction_window_hours)
  }

  # The admin settings refresh (v0-09): the API gets the repo, ref and the token
  # parameter's name; the token itself lives only in that parameter.
  settings_repo                 = var.settings_repo
  settings_ref                  = var.settings_ref
  settings_token_parameter_name = "/techlatam/${var.environment}/settings/github_token"

  # Account deletion (v0-19): the api role may sign out and delete users in this one pool.
  cognito_user_pool_arn = module.auth.user_pool_arn

  # Admin source re-run (v1-21): the api role may invoke this one function, and is told its name.
  ingest_function_arn  = module.ingest.function_arn
  ingest_function_name = module.ingest.function_name

  # The Go tracer on api and mcp (v1-34), off by default, capped per month (v1-65).
  tracing_enabled   = var.tracing_enabled
  trace_monthly_cap = var.trace_monthly_cap

  access_log_retention_in_days = var.log_retention_in_days
  cors_allowed_origins         = ["https://${var.public_hostname}"]

  # Constraint 1: aws_acm_certificate_validation.gateway (this module)
  # builds its own wait from the certificate's domain_validation_options,
  # with no graph edge to the Route 53 records "site" creates from that
  # same data — the wait can otherwise start racing DNS propagation
  # against its own timeout. "site"'s own certificate wait has the same
  # problem the other direction (this module needs site's DNS records;
  # site needs this module's certificate first), so a module-level
  # depends_on between "api" and "site" cycles (verified: a two-module
  # reproduction of exactly this shape with depends_on in either
  # direction fails terraform validate with "Error: Cycle", kept in this
  # work package's handover note rather than committed here). This
  # expression instead threads site's own FQDN output through the one
  # input that already feeds the wait resource's timeouts block
  # (variables_domain.tf's acm_validation_timeout_minutes), without
  # changing its value (always 30: length(...) * 0 is always 0) — the
  # length() reference alone is what forces Terraform to resolve site's
  # DNS records before this module's wait begins. Verified cycle-free
  # with terraform validate (handover note); NOT verified against a real
  # apply (C-002 forbids plan/apply in this mission) — whether an AWS
  # resource's timeouts block genuinely tolerates a value only known
  # after apply is exactly the kind of thing only a real first apply can
  # confirm (infra/RUNBOOK.md, WP12, should watch this specific wait on
  # that first apply).
  acm_validation_timeout_minutes = 30 + length(module.site.api_certificate_validation_record_fqdns) * 0
}

module "ingest" {
  source = "../../modules/ingest"

  name_prefix                    = local.name_prefix
  tags                           = local.tags
  schedule_expression            = var.ingest_schedule_expression
  schedule_enabled               = var.ingest_schedule_enabled
  memory_size                    = var.ingest_memory_size
  timeout                        = var.ingest_timeout
  reserved_concurrent_executions = var.ingest_reserved_concurrent_executions
  log_retention_in_days          = var.log_retention_in_days
  # Constraint 4: the pooled parameter only, same reasoning as "api" above.
  parameter_arns = [module.data.database_url_parameter_arn]
  # DATABASE_URL_PARAMETER is that same pooled ARN: cmd/ingest reads its value itself at start-up.
  environment_variables = {
    LOG_LEVEL              = "info"
    DATABASE_URL_PARAMETER = module.data.database_url_parameter_arn
    # The ECB daily reference rates (v1-59, AGENTS.md exception 9): read only by the scheduled run, never an admin re-run.
    FX_SOURCE_URL = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"
  }
  # The cost module's alerts topic is reused: a failed run emails the maintainer.
  alarm_topic_arn   = module.cost.topic_arn
  tracing_enabled   = var.tracing_enabled
  trace_monthly_cap = var.trace_monthly_cap
}

# SLO filters and alarms (v1-34): off by default, never on in dev, no dashboard (v1-65).
module "slo" {
  source = "../../modules/slo"

  name_prefix           = local.name_prefix
  tags                  = local.tags
  alarms_enabled        = var.slo_alarms_enabled
  alarm_topic_arn       = module.cost.topic_arn
  mcp_log_group_name    = module.api.mcp_log_group_name
  ingest_log_group_name = module.ingest.log_group_name
  ingest_max_duration_s = var.slo_ingest_max_duration_s
  list_new_jobs_p95_ms  = var.slo_list_new_jobs_p95_ms
  sources_failed_pct    = var.slo_sources_failed_pct
}

# "site" and "deploy-identity" are wired in modules_site.tf — split out
# once this file reached NFR-008's 200-line ceiling (infra/modules/
# README.md's Size section sanctions this move). Still the same fixed
# order (data, auth, cost, api, ingest, slo, site, deploy-identity): Terraform
# does not care which file a module call lives in, and
# infra/envs/parity-check.sh concatenates both roots' *.tf files in the
# same (alphabetical) order before comparing, so the split is identical
# in both roots and changes nothing about the order the check enforces.
