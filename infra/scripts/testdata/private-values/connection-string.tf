# connection-string.tf — planted positive control for
# check-no-private-values.sh's CONN_STRING rule (kitty-specs WP11 T048),
# the highest-severity rule: a Postgres connection string, with
# credentials. Structurally valid, semantically impossible (spec C-005):
# an .invalid host and an obviously-fake password.
terraform {
  required_version = "~> 1.17.2"
}

locals {
  # checkov:skip=CKV_SECRET_4:fixture only, never applied/planned (C-002); fake password, planted on purpose for check-no-private-values.sh (WP11 T048). Review by 2027-05-30.
  fixture_database_url = "postgresql://appuser:not-a-real-password@db.example.invalid:5432/techlatam"
}

output "fixture_database_url" {
  description = "Echoes the planted CONN_STRING value so tflint's unused-declaration rule has no finding of its own here."
  value       = local.fixture_database_url
}
