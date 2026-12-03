# neon-id.tf — planted positive control for check-no-private-values.sh's
# NEON_ID rule (kitty-specs WP11 T048): a database project identifier in
# the shape the Neon provider uses (word-word-hex8), outside the
# documented fake (example-project-00000000, infra/example.tfvars) —
# invented, non-repeating suffix (spec C-005): never a real project.
terraform {
  required_version = "~> 1.17.2"
}

locals {
  fixture_neon_project_id = "swift-river-a1b2c3d4"
}

output "fixture_neon_project_id" {
  description = "Echoes the planted NEON_ID value so tflint's unused-declaration rule has no finding of its own here."
  value       = local.fixture_neon_project_id
}
