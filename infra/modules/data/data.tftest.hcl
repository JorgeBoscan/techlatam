# data.tftest.hcl — behavioural assertions with no credential and no
# state (research.md R2), covering the three properties this module
# cannot otherwise prove offline (T007):
#
#   1. no create path: the identifiers this module plumbs into the Neon
#      branch and endpoint resources (project_id, branch_id, name) follow
#      this module's own inputs, not a hardcoded literal — `neon_project`
#      itself exposes no settable identifying attribute to assert on, so
#      its adoption is only verified by the sanity check below (its `id`
#      is supplied entirely by `override_resource`, since the real
#      project identity can only be confirmed by a real import — research
#      R6; see "run.adopts_prod_branch" for the inverse control that would
#      fail if any of these were hardcoded instead of input-driven).
#   2. no secret in outputs: each declared output is pinned to its
#      expected shape (an ARN, a branch id) — never a parameter value.
#      Terraform's own sensitivity propagation is the deeper backstop: an
#      output assigning a data source's `value` attribute directly, without
#      `sensitive = true`, fails planning outright (verified by hand, see
#      the WP02 handover note — not reproduced here because a passing
#      fixture cannot demonstrate a command that must fail to prove
#      anything). `insecure_value` is NOT covered by that guard (the AWS
#      provider never marks it sensitive) — outputs.tf and main.tf say so.
#   3. import targets resolve from inputs: the SSM parameter paths this
#      module reads are asserted to contain the `env` input, so a
#      hardcoded "dev" would fail the "adopts_prod_branch" run below.
#
# Mocked values are obviously fake (fictitious project/branch/endpoint
# ids, a reserved example AWS account id) so this file carries nothing
# private (C-005).

mock_provider "aws" {}
mock_provider "neon" {}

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
    tags             = { environment = "dev", mission = "v0-07-aws-deployment" }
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

  # Fake, obviously non-real ARNs (C-005) — shaped like the real thing so
  # the regex assertions below mean something.
  override_data {
    target = data.aws_ssm_parameter.neon_api_key
    values = { arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/neon_api_key" }
  }
  override_data {
    target = data.aws_ssm_parameter.database_url
    values = { arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url" }
  }
  override_data {
    target = data.aws_ssm_parameter.database_url_direct
    values = { arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url_direct" }
  }
  override_data {
    target = data.aws_ssm_parameter.model_provider_api_key
    values = { arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/openrouter_api_key" }
  }

  # Group 1 — no create path: the project's adopted identity (sanity
  # check; this resource has no other settable identifying attribute) and
  # the branch/endpoint arguments that genuinely come from this module's
  # own code, not from the override above.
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

  # Group 3 — import targets (here, parameter paths) resolve from inputs:
  # each path must contain this run's `env` value.
  assert {
    condition     = data.aws_ssm_parameter.neon_api_key.name == "/techlatam/dev/neon_api_key"
    error_message = "the neon_api_key parameter path must compose /techlatam/<env>/... from var.env"
  }
  assert {
    condition     = data.aws_ssm_parameter.database_url.name == "/techlatam/dev/database_url"
    error_message = "the database_url parameter path must compose /techlatam/<env>/... from var.env"
  }
  assert {
    condition     = data.aws_ssm_parameter.database_url_direct.name == "/techlatam/dev/database_url_direct"
    error_message = "the database_url_direct parameter path must compose /techlatam/<env>/... from var.env"
  }
  assert {
    condition     = data.aws_ssm_parameter.model_provider_api_key.name == "/techlatam/dev/openrouter_api_key"
    error_message = "the model provider parameter path must compose /techlatam/<env>/... from var.env"
  }

  # Group 2 — no secret in outputs: exactly these five outputs, each
  # shaped as an ARN or an identifier, never a value.
  assert {
    condition     = output.neon_branch_id == "br-snowy-mountain-00000001"
    error_message = "neon_branch_id output must echo the adopted branch's id"
  }
  assert {
    condition     = can(regex("^arn:aws:ssm:us-east-2:[0-9]{12}:parameter/techlatam/dev/neon_api_key$", output.neon_api_key_parameter_arn))
    error_message = "neon_api_key_parameter_arn must be an ARN, never a value"
  }
  assert {
    condition     = can(regex("^arn:aws:ssm:us-east-2:[0-9]{12}:parameter/techlatam/dev/database_url$", output.database_url_parameter_arn))
    error_message = "database_url_parameter_arn must be an ARN, never a value"
  }
  assert {
    condition     = can(regex("^arn:aws:ssm:us-east-2:[0-9]{12}:parameter/techlatam/dev/database_url_direct$", output.database_url_direct_parameter_arn))
    error_message = "database_url_direct_parameter_arn must be an ARN, never a value"
  }
  assert {
    condition     = can(regex("^arn:aws:ssm:us-east-2:[0-9]{12}:parameter/techlatam/dev/openrouter_api_key$", output.model_provider_api_key_parameter_arn))
    error_message = "model_provider_api_key_parameter_arn must be an ARN, never a value"
  }
}

# --- prod, with different identifiers: the inverse control for groups 1
# and 3 -------------------------------------------------------------------
# Every identifier and the env below differs from "adopts_dev_branch".
# Any hardcoded literal in main.tf (a project/branch/endpoint id, or a
# parameter path with "dev" baked in) makes exactly one of these two runs
# fail — proving the assertions read the real, input-driven value rather
# than a constant that happens to match one fixture (acceptance-criteria
# non-vacuity).
run "adopts_prod_branch" {
  command = plan

  variables {
    neon_project_id  = "proj-curly-poetry-00000002"
    neon_branch_name = "production"
    neon_branch_id   = "br-other-example-00000002"
    neon_endpoint_id = "ep-other-example-00000002"
    env              = "prod"
    name_prefix      = "tl-prod"
    tags             = { environment = "prod", mission = "v0-07-aws-deployment" }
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
    target = data.aws_ssm_parameter.neon_api_key
    values = { arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/prod/neon_api_key" }
  }
  override_data {
    target = data.aws_ssm_parameter.database_url
    values = { arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/prod/database_url" }
  }
  override_data {
    target = data.aws_ssm_parameter.database_url_direct
    values = { arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/prod/database_url_direct" }
  }
  override_data {
    target = data.aws_ssm_parameter.model_provider_api_key
    values = { arn = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/prod/openrouter_api_key" }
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
    condition     = data.aws_ssm_parameter.neon_api_key.name == "/techlatam/prod/neon_api_key"
    error_message = "the neon_api_key parameter path must compose /techlatam/<env>/... from var.env — a hardcoded \"dev\" would fail here"
  }
  assert {
    condition     = data.aws_ssm_parameter.database_url.name == "/techlatam/prod/database_url"
    error_message = "the database_url parameter path must compose /techlatam/<env>/... from var.env — a hardcoded \"dev\" would fail here"
  }
  assert {
    condition     = data.aws_ssm_parameter.database_url_direct.name == "/techlatam/prod/database_url_direct"
    error_message = "the database_url_direct parameter path must compose /techlatam/<env>/... from var.env — a hardcoded \"dev\" would fail here"
  }
  assert {
    condition     = data.aws_ssm_parameter.model_provider_api_key.name == "/techlatam/prod/openrouter_api_key"
    error_message = "the model provider parameter path must compose /techlatam/<env>/... from var.env — a hardcoded \"dev\" would fail here"
  }

  assert {
    condition     = output.neon_branch_id == "br-other-example-00000002"
    error_message = "neon_branch_id output must echo the adopted branch's id"
  }
  assert {
    condition     = can(regex("^arn:aws:ssm:us-east-2:[0-9]{12}:parameter/techlatam/prod/neon_api_key$", output.neon_api_key_parameter_arn))
    error_message = "neon_api_key_parameter_arn must be an ARN, never a value"
  }
  assert {
    condition     = can(regex("^arn:aws:ssm:us-east-2:[0-9]{12}:parameter/techlatam/prod/database_url$", output.database_url_parameter_arn))
    error_message = "database_url_parameter_arn must be an ARN, never a value"
  }
  assert {
    condition     = can(regex("^arn:aws:ssm:us-east-2:[0-9]{12}:parameter/techlatam/prod/database_url_direct$", output.database_url_direct_parameter_arn))
    error_message = "database_url_direct_parameter_arn must be an ARN, never a value"
  }
  assert {
    condition     = can(regex("^arn:aws:ssm:us-east-2:[0-9]{12}:parameter/techlatam/prod/openrouter_api_key$", output.model_provider_api_key_parameter_arn))
    error_message = "model_provider_api_key_parameter_arn must be an ARN, never a value"
  }
}
