# settings.tf — where the settings refresh's GitHub token lives (v0-09, T053).
#
# Terraform does NOT create the parameter. The maintainer creates one SecureString
# by hand, under the name in settings_token_parameter_name, before applying and
# sets the real token as its value (infra/modules/api/README.md). A parameter
# resource would hold its value in Terraform state, which
# infra/scripts/check-no-secret-reads.sh forbids; modules/data names its four
# secrets the same way. Terraform only builds the parameter's ARN from the name,
# for the api role's one read statement (iam.tf), and passes the name, never the
# value, to the function (functions.tf). A standard-tier parameter is free
# (infra/COSTS.md).

data "aws_caller_identity" "current" {}

data "aws_region" "current" {}

locals {
  # An SSM parameter ARN is arn:aws:ssm:<region>:<account>:parameter/<name>, where
  # the name's own leading slash is not repeated (the same rule as modules/data).
  settings_token_parameter_arn = "arn:aws:ssm:${data.aws_region.current.region}:${data.aws_caller_identity.current.account_id}:parameter/${trimprefix(var.settings_token_parameter_name, "/")}"

  # A budget ARN is arn:aws:budgets::<account>:budget/<name> (no region), for the api role's one spend read (iam.tf).
  budget_arn = "arn:aws:budgets::${data.aws_caller_identity.current.account_id}:budget/${var.budget_name}"
}
