# modules_site.tf — "site" and "deploy-identity", split out of
# modules.tf once that file reached NFR-008's 200-line ceiling. Still
# the same fixed order as envs/dev/modules_site.tf (parity-check.sh
# concatenates both roots' *.tf files in filename order before
# comparing, so the split changes nothing about the order the check
# enforces).

# C-009 / constraint 2: the aliased provider, same reasoning as "auth"
# in modules.tf.
#
# Zone-ownership asymmetry (data-model.md's Environment table): this
# call passes zone.tf's own resource id directly — the one point where
# this root differs in SHAPE, not just value, from envs/dev's equivalent
# argument (dev passes var.hosted_zone_id instead, since dev creates no
# zone). infra/envs/parity-check.sh allowlists this asymmetry by name.
#
# Apply-order note for constraint 1's auth half and constraint 6
# (auth/README.md's "Day 6" section; modules.tf's "auth" module call
# carries the full reasoning): this call's own site_a/site_aaaa apex
# records, and its auth_a/auth_certificate_validation records, both
# depend on "auth"'s outputs already (ordinary data flow, no depends_on
# needed for THAT direction) — what Terraform's graph does NOT express,
# and what no conduit in either module can express without editing a
# module this work package does not own, is "auth"'s own custom-domain
# creation waiting for THIS call's apex record, and "auth"'s own
# certificate-validation wait not racing THIS call's DNS validation
# record for that certificate. Both are runbook steps, not Terraform
# dependencies (infra/RUNBOOK.md, WP12).
module "site" {
  source = "../../modules/site"
  providers = {
    aws           = aws
    aws.us_east_1 = aws.us_east_1
  }

  name_prefix     = local.name_prefix
  tags            = local.tags
  public_hostname = var.public_hostname
  hosted_zone_id  = aws_route53_zone.shared.zone_id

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

  # Constraint 5 (prod's half): auth's real custom-domain outputs,
  # unlike dev's explicit null (envs/dev/modules_site.tf's "site" call
  # carries the full reasoning for the null/"" mismatch this validation
  # guards against).
  auth_domain_name                    = local.auth_domain_name
  auth_target_domain_name             = module.auth.custom_domain_cloudfront_distribution
  auth_target_hosted_zone_id          = module.auth.custom_domain_cloudfront_distribution_zone_id
  auth_certificate_validation_records = module.auth.custom_domain_certificate_validation_records

  # Dev-only gate (v0-39): off here, so prod's function code and headers
  # policy are exactly what they were.
  basic_auth = null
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
  # table): this call creates the account-wide provider; dev's call
  # looks it up. Apply-order consequence: this root must apply before
  # dev's the one time this resource does not already exist
  # (infra/RUNBOOK.md, WP12). Allowlisted by name in
  # infra/envs/parity-check.sh.
  create_oidc_provider = true

  # Prod's shape of the subject condition: a protected GitHub Environment
  # with required approval, pinned to a release-tag pattern (FR-014).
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
