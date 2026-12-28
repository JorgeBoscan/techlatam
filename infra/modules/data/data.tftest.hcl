# data.tftest.hcl — behavioural assertions with no credential and no
# state (research.md R2), covering what this module cannot otherwise prove
# offline:
#
#   1. no create path: the identifiers this module plumbs into the Neon
#      branch and endpoint resources (project_id, branch_id, name) follow
#      this module's own inputs, not a hardcoded literal — `neon_project`
#      itself exposes no settable identifying attribute to assert on, so
#      its adoption is only verified by the sanity check below (its `id`
#      is supplied entirely by `override_resource`, since the real
#      project identity can only be confirmed by a real import — research
#      R6). "adopts_prod_branch" is the inverse control: it would fail if
#      any of these were hardcoded instead of input-driven.
#   2. the four parameter ARNs: built from the looked-up region, the
#      looked-up account id and the parameter name, never from a read of
#      the parameter (so no secret value can reach state). Each output is
#      compared whole, with ==, against a literal ARN, in dev and in prod,
#      for the default names and for names overridden with and without a
#      leading slash (a leading slash must never double, and its absence
#      must give the same form).
#
# The account id and region are replaced by obviously fake values
# (000000000000 and 111111111111, reserved-looking) so this file carries
# nothing private (C-005).

mock_provider "aws" {}
mock_provider "neon" {}

# Fallback ids for the three imports, so the runs that only check a refused
# input can plan at all; every other run sets its own, which take precedence.
override_resource {
  target = neon_project.this
  values = { id = "proj-fallback-00000000" }
}
override_resource {
  target = neon_branch.this
  values = { id = "br-fallback-00000000" }
}
override_resource {
  target = neon_endpoint.this
  values = { id = "ep-fallback-00000000" }
}

# --- dev: representative inputs ---------------------------------------
run "adopts_dev_branch" {
  command = plan

  variables {
    neon_project_id  = "proj-shiny-cell-00000001"
    neon_branch_name = "dev"
    neon_branch_id   = "br-snowy-mountain-00000001"
    neon_endpoint_id = "ep-black-mouse-00000001"
    env              = "dev"
    name_prefix      = "tl-dev"
    tags             = { environment = "dev", mission = "v0-08-aws-startup" }
  }

  # Import blocks cannot run against a mock provider (R1/C-002): mocked
  # providers have no real object to read, so each imported resource's
  # unresolvable attributes need an explicit value here. `id` is the only
  # attribute every one of the three resources needs mocked; every other
  # attribute asserted below is left to the module's own configuration, so
  # these overrides cannot make a hardcoded-literal regression pass.
  override_resource {
    target = neon_project.this
    values = { id = "proj-shiny-cell-00000001" }
  }
  override_resource {
    target = neon_branch.this
    values = { id = "br-snowy-mountain-00000001" }
  }
  override_resource {
    target = neon_endpoint.this
    values = { id = "ep-black-mouse-00000001" }
  }
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }

  assert {
    condition     = neon_project.this.id == "proj-shiny-cell-00000001"
    error_message = "the adopted project must carry the input project id, never a literal"
  }
  assert {
    condition     = neon_branch.this.project_id == var.neon_project_id
    error_message = "the branch's project_id must come from var.neon_project_id, never a literal"
  }
  assert {
    condition     = neon_branch.this.name == var.neon_branch_name
    error_message = "the branch's name must come from var.neon_branch_name, never a literal"
  }
  assert {
    condition     = neon_endpoint.this.project_id == var.neon_project_id
    error_message = "the endpoint's project_id must come from var.neon_project_id, never a literal"
  }
  assert {
    condition     = neon_endpoint.this.branch_id == var.neon_branch_id
    error_message = "the endpoint's branch_id must come from var.neon_branch_id, never a literal"
  }
  assert {
    condition     = output.neon_branch_id == "br-snowy-mountain-00000001"
    error_message = "neon_branch_id output must echo the adopted branch's id"
  }

  assert {
    condition     = output.neon_api_key_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/neon_api_key"
    error_message = "neon_api_key_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/dev/neon_api_key"
  }
  assert {
    condition     = output.database_url_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"
    error_message = "database_url_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/dev/database_url"
  }
  assert {
    condition     = output.database_url_direct_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url_direct"
    error_message = "database_url_direct_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/dev/database_url_direct"
  }
  assert {
    condition     = output.model_provider_api_key_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/openrouter_api_key"
    error_message = "model_provider_api_key_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/dev/openrouter_api_key"
  }
  assert {
    condition     = output.ai_subject_key_secret_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/ai_subject_key_secret"
    error_message = "ai_subject_key_secret_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/dev/ai_subject_key_secret"
  }
  assert {
    condition     = output.admin_totp_key_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/admin_totp_key"
    error_message = "admin_totp_key_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/dev/admin_totp_key"
  }
}

# --- prod, with different identifiers: the inverse control ---------------
# Every identifier, the env, the region and the account below differ from
# "adopts_dev_branch". A hardcoded "dev", region or account in main.tf
# makes exactly one of these two runs fail.
run "adopts_prod_branch" {
  command = plan

  variables {
    neon_project_id  = "proj-curly-poetry-00000002"
    neon_branch_name = "production"
    neon_branch_id   = "br-other-example-00000002"
    neon_endpoint_id = "ep-other-example-00000002"
    env              = "prod"
    name_prefix      = "tl-prod"
    tags             = { environment = "prod", mission = "v0-08-aws-startup" }
  }

  override_resource {
    target = neon_project.this
    values = { id = "proj-curly-poetry-00000002" }
  }
  override_resource {
    target = neon_branch.this
    values = { id = "br-other-example-00000002" }
  }
  override_resource {
    target = neon_endpoint.this
    values = { id = "ep-other-example-00000002" }
  }
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "111111111111" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "eu-west-1" }
  }

  assert {
    condition     = neon_project.this.id == "proj-curly-poetry-00000002"
    error_message = "the adopted project must carry the input project id, never a literal"
  }
  assert {
    condition     = neon_branch.this.project_id == var.neon_project_id
    error_message = "the branch's project_id must come from var.neon_project_id, never a literal"
  }
  assert {
    condition     = neon_branch.this.name == var.neon_branch_name
    error_message = "the branch's name must come from var.neon_branch_name, never a literal"
  }
  assert {
    condition     = neon_endpoint.this.project_id == var.neon_project_id
    error_message = "the endpoint's project_id must come from var.neon_project_id, never a literal"
  }
  assert {
    condition     = neon_endpoint.this.branch_id == var.neon_branch_id
    error_message = "the endpoint's branch_id must come from var.neon_branch_id, never a literal"
  }
  assert {
    condition     = output.neon_branch_id == "br-other-example-00000002"
    error_message = "neon_branch_id output must echo the adopted branch's id"
  }

  assert {
    condition     = output.neon_api_key_parameter_arn == "arn:aws:ssm:eu-west-1:111111111111:parameter/techlatam/prod/neon_api_key"
    error_message = "neon_api_key_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/prod/neon_api_key — a hardcoded \"dev\", region or account would fail here"
  }
  assert {
    condition     = output.database_url_parameter_arn == "arn:aws:ssm:eu-west-1:111111111111:parameter/techlatam/prod/database_url"
    error_message = "database_url_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/prod/database_url — a hardcoded \"dev\", region or account would fail here"
  }
  assert {
    condition     = output.database_url_direct_parameter_arn == "arn:aws:ssm:eu-west-1:111111111111:parameter/techlatam/prod/database_url_direct"
    error_message = "database_url_direct_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/prod/database_url_direct — a hardcoded \"dev\", region or account would fail here"
  }
  assert {
    condition     = output.model_provider_api_key_parameter_arn == "arn:aws:ssm:eu-west-1:111111111111:parameter/techlatam/prod/openrouter_api_key"
    error_message = "model_provider_api_key_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/prod/openrouter_api_key — a hardcoded \"dev\", region or account would fail here"
  }
  assert {
    condition     = output.ai_subject_key_secret_parameter_arn == "arn:aws:ssm:eu-west-1:111111111111:parameter/techlatam/prod/ai_subject_key_secret"
    error_message = "ai_subject_key_secret_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/prod/ai_subject_key_secret"
  }
  assert {
    condition     = output.admin_totp_key_parameter_arn == "arn:aws:ssm:eu-west-1:111111111111:parameter/techlatam/prod/admin_totp_key"
    error_message = "admin_totp_key_parameter_arn must be exactly arn:aws:ssm:<region>:<account>:parameter/techlatam/prod/admin_totp_key"
  }
}

# --- name overrides, both ways ---------------------------------------------
# An override with a leading slash must not give "parameter//...", and one
# without must give the same single-slash form. All four overrides are set
# in each run and each ARN is compared whole.
run "overrides_with_leading_slash" {
  command = plan

  variables {
    neon_project_id                       = "proj-shiny-cell-00000001"
    neon_branch_name                      = "dev"
    neon_branch_id                        = "br-snowy-mountain-00000001"
    neon_endpoint_id                      = "ep-black-mouse-00000001"
    env                                   = "dev"
    name_prefix                           = "tl-dev"
    neon_api_key_parameter_name           = "/extra/alpha"
    database_url_parameter_name           = "/extra/bravo"
    database_url_direct_parameter_name    = "/extra/charlie"
    model_provider_api_key_parameter_name = "/extra/delta"
  }

  override_resource {
    target = neon_project.this
    values = { id = "proj-shiny-cell-00000001" }
  }
  override_resource {
    target = neon_branch.this
    values = { id = "br-snowy-mountain-00000001" }
  }
  override_resource {
    target = neon_endpoint.this
    values = { id = "ep-black-mouse-00000001" }
  }
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }

  assert { # checkov:skip=CKV_SECRET_6: a fake SSM parameter name and ARN, no credential (C-005) — review by 2027-05-30
    condition     = output.neon_api_key_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/extra/alpha"
    error_message = "a neon_api_key name with a leading slash must give parameter/extra/alpha, with no doubled slash"
  }
  assert {
    condition     = output.database_url_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/extra/bravo"
    error_message = "a database_url name with a leading slash must give parameter/extra/bravo, with no doubled slash"
  }
  assert {
    condition     = output.database_url_direct_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/extra/charlie"
    error_message = "a database_url_direct name with a leading slash must give parameter/extra/charlie, with no doubled slash"
  }
  assert { # checkov:skip=CKV_SECRET_6: a fake SSM parameter name and ARN, no credential (C-005) — review by 2027-05-30
    condition     = output.model_provider_api_key_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/extra/delta"
    error_message = "a model provider name with a leading slash must give parameter/extra/delta, with no doubled slash"
  }
}

run "overrides_without_leading_slash" {
  command = plan

  variables {
    neon_project_id                       = "proj-shiny-cell-00000001"
    neon_branch_name                      = "dev"
    neon_branch_id                        = "br-snowy-mountain-00000001"
    neon_endpoint_id                      = "ep-black-mouse-00000001"
    env                                   = "dev"
    name_prefix                           = "tl-dev"
    neon_api_key_parameter_name           = "extra/alpha" # checkov:skip=CKV_SECRET_6: a fake SSM parameter name, no credential (C-005) — review by 2027-05-30
    database_url_parameter_name           = "extra/bravo"
    database_url_direct_parameter_name    = "extra/charlie"
    model_provider_api_key_parameter_name = "extra/delta"
  }

  override_resource {
    target = neon_project.this
    values = { id = "proj-shiny-cell-00000001" }
  }
  override_resource {
    target = neon_branch.this
    values = { id = "br-snowy-mountain-00000001" }
  }
  override_resource {
    target = neon_endpoint.this
    values = { id = "ep-black-mouse-00000001" }
  }
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }

  assert {
    condition     = output.neon_api_key_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/extra/alpha"
    error_message = "a neon_api_key name without a leading slash must give the same form, parameter/extra/alpha"
  }
  assert {
    condition     = output.database_url_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/extra/bravo"
    error_message = "a database_url name without a leading slash must give the same form, parameter/extra/bravo"
  }
  assert {
    condition     = output.database_url_direct_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/extra/charlie"
    error_message = "a database_url_direct name without a leading slash must give the same form, parameter/extra/charlie"
  }
  assert {
    condition     = output.model_provider_api_key_parameter_arn == "arn:aws:ssm:us-east-2:000000000000:parameter/extra/delta"
    error_message = "a model provider name without a leading slash must give the same form, parameter/extra/delta"
  }
}

# --- branch name per environment (v1-77) --------------------------------
# Dev has a Neon project of its own; its root branch is "dev" (renamed in the
# console) or "main" (the API and CLI default). "production" is prod's alone:
# it is the one name that would let a dev call adopt prod's live branch.
run "dev_accepts_main" {
  command = plan

  variables {
    neon_project_id  = "proj-shiny-cell-00000001"
    neon_branch_name = "main"
    neon_branch_id   = "br-snowy-mountain-00000001"
    neon_endpoint_id = "ep-black-mouse-00000001"
    env              = "dev"
    name_prefix      = "tl-dev"
  }

  override_resource {
    target = neon_project.this
    values = { id = "proj-shiny-cell-00000001" }
  }
  override_resource {
    target = neon_branch.this
    values = { id = "br-snowy-mountain-00000001" }
  }
  override_resource {
    target = neon_endpoint.this
    values = { id = "ep-black-mouse-00000001" }
  }
  override_data {
    target = data.aws_caller_identity.current
    values = { account_id = "000000000000" }
  }
  override_data {
    target = data.aws_region.current
    values = { region = "us-east-2" }
  }

  assert {
    condition     = neon_branch.this.name == "main"
    error_message = "dev must be able to adopt its own project's root branch named main"
  }
}

run "dev_refuses_production" {
  command = plan

  variables {
    neon_project_id  = "proj-shiny-cell-00000001"
    neon_branch_name = "production"
    neon_branch_id   = "br-snowy-mountain-00000001"
    neon_endpoint_id = "ep-black-mouse-00000001"
    env              = "dev"
    name_prefix      = "tl-dev"
  }

  expect_failures = [var.neon_branch_name]
}

run "prod_refuses_dev" {
  command = plan

  variables {
    neon_project_id  = "proj-shiny-cell-00000001"
    neon_branch_name = "dev"
    neon_branch_id   = "br-snowy-mountain-00000001"
    neon_endpoint_id = "ep-black-mouse-00000001"
    env              = "prod"
    name_prefix      = "tl-prod"
  }

  expect_failures = [var.neon_branch_name]
}
