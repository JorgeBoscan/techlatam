# testdata/absence_fixture — throwaway fixture used only by
# ingest.tftest.hcl's "no function URL" positive control (T018). Not part
# of the module's own five-file layout and not scanned by
# infra/scripts/offline-checks.sh's module-coverage check (that check
# globs `modules/*/` one level under infra/modules/, never a module's own
# subdirectory, so this fixture needs no `caller` of its own).
#
# `aws_lambda_function_url.ingest` cannot be asserted absent from the real
# ingest module by referencing it directly: that resource type is never
# declared in main.tf, and referencing an undeclared resource address is
# a configuration error ("Reference to undeclared resource"), not a false
# runtime assertion — confirmed by hand while writing this test, nothing
# in `.tftest.hcl`'s assert language can distinguish "this resource type
# does not exist anywhere in the configuration" from a typo. This fixture
# exists solely so ingest.tftest.hcl's assertion mechanics are proven
# non-vacuous: it declares the one shape the real module must never have,
# so a sibling run against this fixture can assert it is visible when
# genuinely present. The real module's absence of a function URL is
# enforced statically — and the check has to exclude this very fixture,
# or it would flag on itself:
#
#   grep -rn 'aws_lambda_function_url' infra/modules/ingest --include='*.tf' --exclude-dir=testdata
#
# finding nothing but a comment in main.tf, not by `terraform test`.
# Checked in this WP's Test Strategy; not yet run in CI — WP11 owns wiring
# repo-level greps like this one into .github/workflows/ci.yml's terraform job.
terraform {
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0"
    }
  }
}

# A function URL would be an unauthenticated (or IAM-gated, still
# internet-reachable) invocation route in front of this fixture's
# function — exactly the shape main.tf's comment says the real ingest
# function must never have. No real `aws_lambda_function` backs this:
# under `mock_provider`, `function_name` needs no real function to point
# at, and this fixture exists only to be referenced by address, never
# applied for real.
resource "aws_lambda_function_url" "fixture" {
  function_name      = "ingest-fixture"
  authorization_type = "AWS_IAM"
}
