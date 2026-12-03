# email.tf — planted positive control for check-no-private-values.sh's
# EMAIL rule (kitty-specs WP11 T048): an address-shaped token outside the
# allowed example domains. Invented mailbox and domain (spec C-005):
# never a real address.
terraform {
  required_version = "~> 1.17.2"
}

locals {
  fixture_alert_email = "ops-team@jobs-latam-fixture-corp.com"
}

output "fixture_alert_email" {
  description = "Echoes the planted EMAIL value so tflint's unused-declaration rule has no finding of its own here."
  value       = local.fixture_alert_email
}
