locals {
  note = "a" # looks like <<EOT
}

data "aws_ssm_parameter" "database_url" {
  name = "/example/database_url"
}
