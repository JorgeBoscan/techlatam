# domain.tf — planted positive control for check-no-private-values.sh's
# DOMAIN rule (kitty-specs WP11 T048): a domain-shaped token outside the
# allowed set (not example.com/.org/.invalid, not an AWS/GitHub/
# Terraform-registry domain). Invented, fake company name — structurally
# valid, semantically impossible (spec C-005): never a real registration.
terraform {
  required_version = "~> 1.17.2"
}

locals {
  fixture_hostname = "jobs-latam-fixture-corp.com"
}

output "fixture_hostname" {
  description = "Echoes the planted DOMAIN value so tflint's unused-declaration rule has no finding of its own here."
  value       = local.fixture_hostname
}
