# suppression-no-reason.tf — planted positive control for
# check-no-forbidden-types.sh's SUPPRESSION_NO_REASON rule (kitty-specs
# WP11 T052; NFR-002): a checkov:skip with nothing after the colon, and
# a tflint-ignore with no second `#`-reason — this project's own
# convention (infra/modules/data/variables.tf), not something tflint
# itself parses.
terraform {
  required_version = "~> 1.17.2"
}

locals {
  # checkov:skip=CKV_AWS_999:
  fixture_a = "no reason at all after the colon"

  # tflint-ignore: terraform_unused_declarations
  fixture_b = "no second # reason here"
}

output "fixture" {
  description = "Uses both locals so tflint's unused-declaration rule has no finding of its own here."
  value       = "${local.fixture_a} / ${local.fixture_b}"
}
