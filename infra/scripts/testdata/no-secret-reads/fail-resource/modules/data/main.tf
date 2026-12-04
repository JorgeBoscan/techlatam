resource "aws_ssm_parameter" "database_url" {
  name  = "/example/database_url"
  type  = "SecureString"
  value = "placeholder"
}
