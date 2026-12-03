# suppression-tfsec-ignore.tf — planted positive control for
# check-no-forbidden-types.sh's tfsec suppression-directive branch
# (NFR-002; review cycle 1: the one suppression shape the WP's
# non-vacuity thesis did not previously cover). Two locals below plant
# the actual directive (never spelled out here in prose, so this header
# itself does not also match the grep pattern it is testing): one with
# nothing after the directive at all, one with a rule id and reason
# text but no review date — the same pair already proven for
# checkov:skip and tflint-ignore above, now proven for this directive
# too.
terraform {
  required_version = "~> 1.17.2"
}

locals {
  # tfsec:ignore
  fixture_a = "no rule id, no reason, nothing after the directive above"

  # tfsec:ignore:aws-s3-enable-versioning -- reason present, no review date
  fixture_b = "has a rule id and a reason, but no expiry"
}

output "fixture" {
  description = "Uses both locals so tflint's unused-declaration rule has no finding of its own here."
  value       = "${local.fixture_a} / ${local.fixture_b}"
}
