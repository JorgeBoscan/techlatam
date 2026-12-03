# modules/orphan — convention-compliant in every way except having a
# caller. It exists so offline-checks.sh's coverage check (FR-017) has a
# positive control: one tree the check must reject, proving the check can
# see the thing it asserts is absent (kitty-specs WP01 T003).
#
# Uses the built-in terraform_data resource so this fixture needs no cloud
# provider, no credential and no network access to validate or test.

terraform {
  required_version = "~> 1.17.2"
}

resource "terraform_data" "sentinel" {
  input = var.sentinel_value
}
