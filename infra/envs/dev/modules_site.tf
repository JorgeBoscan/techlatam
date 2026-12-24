# modules_site.tf — "site" and "deploy-identity", split out of
# modules.tf once that file reached NFR-008's 200-line ceiling. Still
# the same fixed order as envs/prod/modules_site.tf (parity-check.sh
# concatenates both roots' *.tf files in filename order before
# comparing, so the split changes nothing about the order the check
# enforces).

# C-009 / constraint 2: the aliased provider, same reasoning as "auth"
# in modules.tf.
module "site" {
  source = "../../modules/site"
  providers = {
    aws           = aws
    aws.us_east_1 = aws.us_east_1
  }

  name_prefix     = local.name_prefix
  tags            = local.tags
  public_hostname = var.public_hostname

  # Zone-ownership asymmetry (data-model.md's Environment table): dev
  # reads the id prod's root creates and outputs (envs/prod/zone.tf).
  # Apply-order consequence: prod's zone must exist before dev's first
  # apply (infra/RUNBOOK.md, WP12). infra/envs/parity-check.sh allowlists
  # this asymmetry by name rather than treating it as drift.
  hosted_zone_id = var.hosted_zone_id

  api_domain_name = local.api_domain_name
  # The one public API path the site serves from its own address (modules/site/api_origin.tf, v1-64).
  api_origin_domain                  = local.api_domain_name
  api_target_domain_name             = module.api.api_domain_target_domain_name
  api_target_hosted_zone_id          = module.api.api_domain_hosted_zone_id
  api_certificate_validation_records = module.api.certificate_validation_records

  mcp_domain_name           = local.mcp_domain_name
  mcp_target_domain_name    = module.api.mcp_domain_target_domain_name
  mcp_target_hosted_zone_id = module.api.mcp_domain_hosted_zone_id

  # The hosted sign-in hostname (hostname only), from the auth module's
  # output — never a literal. The default CSP's connect-src allows exactly
  # this host so the browser can complete the sign-in code exchange.
  cognito_domain_name = module.auth.hosted_domain

  # Constraint 5: explicit null, not module.auth's outputs. auth's
  # custom_domain_cloudfront_distribution* outputs are empty STRINGS in
  # dev (no custom domain created there), while this module's
  # auth_target_* variables default to null and validate that
  # auth_domain_name/auth_target_domain_name travel together as null ==
  # null — threading auth's "" outputs through here would fail that
  # validation ("" != null). Passed explicitly (not left to default) so
  # both roots declare the same argument names (FR-001).
  auth_domain_name                    = null
  auth_target_domain_name             = null
  auth_target_hosted_zone_id          = null
  auth_certificate_validation_records = {}

  # Dev gate (v0-39): Basic auth, robots.txt and noindex on this site only
  # (dev_gate.tf). Prod passes null here. Allowlisted in parity-check.sh.
  basic_auth = { username = local.site_basic_auth_username, password = random_password.site_basic_auth.result }
}

# Site-log pipeline (v1-24): the private log bucket, CloudFront standard logging
# v2 into it, and the daily summary function. After "site" (it logs that
# distribution) and before "deploy-identity" (which may ship the function's code).
module "sitelogs" {
  source = "../../modules/sitelogs"
  providers = {
    aws           = aws
    aws.us_east_1 = aws.us_east_1
  }

  name_prefix           = local.name_prefix
  tags                  = local.tags
  distribution_arn      = module.site.distribution_arn
  site_host             = var.public_hostname
  log_expiry_days       = var.site_log_expiry_days
  schedule_expression   = var.sitestats_schedule_expression
  memory_size           = var.sitestats_memory_size
  timeout               = var.sitestats_timeout
  log_retention_in_days = var.log_retention_in_days
  # The pooled database parameter only, like "ingest": cmd/sitestats reads its value itself at start-up.
  parameter_arns = [module.data.database_url_parameter_arn]
  environment_variables = {
    LOG_LEVEL              = "info"
    DATABASE_URL_PARAMETER = module.data.database_url_parameter_arn
  }
  alarm_topic_arn = module.cost.topic_arn
  # The daily spend snapshot reads the one budget (v1-55), as the API does.
  budget_name = module.cost.spend_budget_name
}

module "deploy_identity" {
  source = "../../modules/deploy-identity"

  name_prefix       = local.name_prefix
  tags              = local.tags
  github_repository = var.github_repository
  state_bucket_arn  = var.state_bucket_arn

  # OIDC-provider ownership asymmetry (data-model.md's Environment
  # table): prod's call creates the account-wide provider; dev's call
  # looks it up instead. Apply-order consequence: prod must apply before
  # dev the one time this resource does not already exist
  # (infra/RUNBOOK.md, WP12). Allowlisted by name in
  # infra/envs/parity-check.sh.
  create_oidc_provider = false

  # Dev's shape of the subject condition: a bare ref, no protected
  # GitHub Environment (FR-014: dev deploys on every merge to main).
  deploy_ref              = var.deploy_ref
  github_environment      = var.github_environment
  allowed_tag_ref_pattern = var.allowed_tag_ref_pattern

  api_function_arn       = module.api.api_function_arn
  mcp_function_arn       = module.api.mcp_function_arn
  ingest_function_arn    = module.ingest.function_arn
  sitestats_function_arn = module.sitelogs.function_arn
  airank_function_arn    = module.api.airank_function_arn

  # Constraint 4: the DIRECT parameter only, and only here — never the
  # pooled one (that one goes to "api"/"ingest" in modules.tf). A deploy
  # role that could also read the pooled string would be one future
  # change away from using it, and the resulting connection exhaustion
  # would surface as an intermittent production fault, not a Terraform
  # error.
  database_url_direct_parameter_arn = module.data.database_url_direct_parameter_arn

  site_bucket_arn  = module.site.bucket_arn
  distribution_arn = module.site.distribution_arn
}
