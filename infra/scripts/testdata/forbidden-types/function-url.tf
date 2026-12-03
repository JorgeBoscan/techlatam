# function-url.tf — planted positive control for
# check-no-forbidden-types.sh's FUNCTION_URL rule (kitty-specs WP11
# T049). `terraform test` cannot assert this resource type exists
# nowhere (referencing an undeclared type is a configuration error, not
# a failing assertion — infra/modules/ingest's own testdata fixture
# documents this), so this grep is the only thing that actually enforces
# "no public invocation path" (WP04's guarantee).
terraform {
  required_version = "~> 1.17.2"
}

# This fixture exists only to be grepped by check-no-forbidden-types.sh
# (kitty-specs WP11 T049) and is never applied or planned (C-002).
resource "aws_lambda_function_url" "fixture" {
  # checkov:skip=CKV_AWS_258:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  function_name      = "tl-fixture-fn"
  authorization_type = "NONE"
}
