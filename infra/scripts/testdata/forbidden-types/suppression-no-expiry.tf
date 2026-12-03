# suppression-no-expiry.tf — planted positive control for
# check-no-forbidden-types.sh's SUPPRESSION_NO_EXPIRY rule (kitty-specs
# WP11 T052; NFR-002): a checkov:skip (a security finding) with a real
# reason but no "Review by YYYY-MM-DD" expiry date — this project's
# convention for every legitimate checkov:skip in the real tree.
terraform {
  required_version = "~> 1.17.2"
}

locals {
  # checkov:skip=CKV_AWS_997:has a reason but names no review date at all
  fixture = "planted positive control"
}
