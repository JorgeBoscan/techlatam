# This tree exists to be *rejected* by offline-checks.sh's coverage check
# (FR-017): modules/orphan below has no caller anywhere under this envs/
# tree, on purpose. Do not "fix" this by adding a module block for orphan
# here — that defeats the fixture (kitty-specs WP01 T003).

terraform {
  required_version = "~> 1.17.2"
}
