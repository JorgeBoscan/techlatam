# load-balancer.tf — planted positive control for
# check-no-forbidden-types.sh's LOAD_BALANCER rule (kitty-specs WP11
# T049): a load balancer of any kind, which C-004/infra/AGENTS.md forbid
# — every public entry point in this mission is API Gateway or
# CloudFront instead.
terraform {
  required_version = "~> 1.17.2"
}

# This fixture exists only to be grepped by check-no-forbidden-types.sh
# (kitty-specs WP11 T049) and is never applied or planned (C-002).
resource "aws_lb" "fixture" {
  # checkov:skip=CKV_AWS_150:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_91:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_131:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  name               = "tl-fixture-lb"
  internal           = true
  load_balancer_type = "application"
}
