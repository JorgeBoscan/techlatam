locals {
  note = <<-EOT
    /* not a comment: it sits inside a string
  EOT
}

data "aws_ssm_parameter" "database_url" {
  name = "/example/database_url"
}
