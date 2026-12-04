# A comment may name data "aws_ssm_parameter" "x" or aws_secretsmanager_secret_version freely.
// So may a slash comment: ephemeral "aws_secretsmanager_secret_version" "y" {}
data "aws_ssm_parameter" "google_client_id" {
  name = "/example/google_client_id"
}

data "aws_ssm_parameter" "google_client_secret" {
  name = "/example/google_client_secret"
}
