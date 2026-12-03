# backend.hcl — planted positive control for check-no-private-values.sh's
# BACKEND_HCL_TRACKED rule (kitty-specs WP11, "A fifth item"). A real
# backend.hcl holds the actual state-bucket name and must never be
# committed; this fixture is tracked on purpose, to prove the rule fires
# on a tracked backend.hcl regardless of what it contains. Fake values
# only (spec C-005).
bucket = "fixture-state-bucket-00000000"
key    = "envs/fixture/terraform.tfstate"
region = "us-east-2"
