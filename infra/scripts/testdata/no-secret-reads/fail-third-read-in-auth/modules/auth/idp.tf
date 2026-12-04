data "aws_ssm_parameter" "google_client_id" {
  name = "/example/google_client_id"
}

data "aws_ssm_parameter" "google_client_secret" {
  name = "/example/google_client_secret"
}

data "aws_ssm_parameter" "third" {
  name = "/example/third"
}
