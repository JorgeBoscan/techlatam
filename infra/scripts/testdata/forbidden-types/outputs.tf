# outputs.tf — planted positive control for check-no-forbidden-types.sh's
# OUTPUT_LEAK rule (kitty-specs WP11 T049; C-006). Terraform's own
# sensitivity guard blocks `output = <data source>.value` directly, but
# WP02's reviewer confirmed these shapes all pass it silently — one per
# output below. `local.fixture` stands in for a real sensitive data
# source's attribute object; only the shape matters here, not a real
# resource. `.host_pooler` is planted separately from `.host` (review
# cycle 1): the rule's pattern is `\.host\b`, which on its own would
# miss the `_pooler` variant, so that coverage was unproven without this
# case.
terraform {
  required_version = "~> 1.17.2"
}

locals {
  fixture = {
    value          = "fixture.example.invalid"
    insecure_value = "fixture.example.invalid"
    host           = "fixture.example.invalid"
    host_pooler    = "fixture-pooler.example.invalid"
  }
}

output "fixture_nonsensitive" {
  description = "Planted leak: nonsensitive() strips Terraform's own sensitivity marking."
  value       = nonsensitive(local.fixture.value)
}

output "fixture_insecure_value" {
  description = "Planted leak: insecure_value is never marked sensitive by the AWS/Neon provider."
  value       = local.fixture.insecure_value
}

output "fixture_host" {
  description = "Planted leak: an endpoint's .host attribute, exactly what C-006 forbids an output from carrying."
  value       = local.fixture.host
}

output "fixture_host_pooler" {
  description = "Planted leak: an endpoint's .host_pooler attribute, the pooled-connection sibling of .host."
  value       = local.fixture.host_pooler
}
