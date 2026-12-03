# account-id.tf — planted positive control for check-no-private-values.sh's
# ACCOUNT_ID rule (kitty-specs WP11 T048). This value is fake but
# real-shaped (spec C-005): a random 12-digit number, not the
# all-repeated-digit convention this project's own module tests use for a
# fake account (000000000000, 111111111111, ...), and not the one
# documented AWS-owned allowance (research R4's Lambda adapter layer
# publisher account). The check must still reject it.
terraform {
  required_version = "~> 1.17.2"
}

locals {
  fixture_account_arn = "arn:aws:iam::123456789012:role/fixture-role"
}

output "fixture_account_arn" {
  description = "Echoes the planted ACCOUNT_ID value so tflint's unused-declaration rule has no finding of its own here."
  value       = local.fixture_account_arn
}
