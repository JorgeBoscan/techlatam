# connection-string.tftest.hcl — planted positive control for
# check-no-private-values.sh's CONN_STRING rule inside a *.tftest.hcl
# file (kitty-specs WP11, review cycle 1 finding): the *.tftest.hcl
# exclusion only ever applies to DOMAIN/EMAIL (documented noise from
# Terraform's own test fixtures), never to CONN_STRING/ACCOUNT_ID/
# NEON_ID. Structurally valid, semantically impossible value (spec
# C-005): an .invalid host, an obviously-fake password.
run "fixture_run" {
  command = plan

  variables {
    leaked = "postgresql://fixtureuser:not-a-real-password-3@fixture-ep.example.invalid:5432/techlatam"
  }
}
