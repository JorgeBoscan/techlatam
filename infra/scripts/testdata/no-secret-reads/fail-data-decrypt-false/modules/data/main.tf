data "aws_ssm_parameter" "database_url" {
  name            = "/example/database_url"
  with_decryption = false
}
