locals {
  x = 1 # a/*
}

data "aws_ssm_parameter" "database_url" {
  name = "/example/database_url"
}
