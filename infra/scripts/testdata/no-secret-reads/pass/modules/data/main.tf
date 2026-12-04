# Reading a parameter would put its value in state:
# data "aws_ssm_parameter" "database_url" { with_decryption = true }

data "aws_caller_identity" "current" {}

data "aws_region" "current" {}

locals {
  # An indented comment: resource "aws_ssm_parameter" "z" {}
  // and another: ephemeral "aws_secretsmanager_secret_version" "y" {}
  arn = "arn:aws:ssm:${data.aws_region.current.region}:${data.aws_caller_identity.current.account_id}:parameter/example"
}
