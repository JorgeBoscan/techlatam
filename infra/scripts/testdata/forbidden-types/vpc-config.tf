# vpc-config.tf — planted positive control for
# check-no-forbidden-types.sh's VPC_CONFIG rule (kitty-specs WP11 T049):
# a `vpc_config` block on a Lambda function. This is how a VPC arrives
# without a VPC resource being declared in the SAME module — C-004
# forbids it even though no `resource "aws_vpc"` appears anywhere here.
terraform {
  required_version = "~> 1.17.2"
}

# This fixture exists only to be grepped by check-no-forbidden-types.sh
# (kitty-specs WP11 T049) and is never applied or planned (C-002).
resource "aws_lambda_function" "fixture" {
  # checkov:skip=CKV_AWS_50:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_116:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_272:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_115:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  function_name = "tl-fixture-fn"
  role          = "arn:aws:iam::123456789012:role/fixture"
  handler       = "index.handler"
  runtime       = "provided.al2023"

  vpc_config {
    subnet_ids         = ["subnet-00000000000000000"]
    security_group_ids = ["sg-00000000000000000"]
  }
}
