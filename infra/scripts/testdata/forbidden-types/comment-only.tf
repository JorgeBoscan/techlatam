# comment-only.tf — the discrimination proof for
# check-no-forbidden-types.sh (kitty-specs WP11 T049 validation #2): the
# word VPC appears only in this comment, explaining why no VPC resource
# is declared anywhere in this file — exactly the pattern several merged
# modules use for real. This file must NOT fail the check. If it does,
# the rule is matching prose instead of a `resource "aws_vpc"`
# declaration and is unusable.
#
# Same goes for NAT gateway, load balancer, RDS and always-on compute:
# none of those words below are resource declarations either.
terraform {
  required_version = "~> 1.17.2"
}

locals {
  # No VPC, no NAT gateway, no load balancer, no RDS instance and no
  # always-on compute anywhere in this fixture file — this comment is
  # the only place any of those words appears.
  fixture_note = "see this file's header comment"
}

output "fixture_note" {
  description = "Uses the local so tflint's unused-declaration rule has no finding of its own here."
  value       = local.fixture_note
}
