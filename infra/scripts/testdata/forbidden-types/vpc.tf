# vpc.tf — planted positive control for check-no-forbidden-types.sh's
# PRIVATE_NETWORK rule (kitty-specs WP11 T049): a private-network
# resource declaration, which C-004/ARCHITECTURE §1 forbid anywhere in
# this mission's definition.
terraform {
  required_version = "~> 1.17.2"

  # Declared once here for the whole fixture directory — tflint combines
  # every *.tf file under one directory into a single module and only
  # needs one required_providers block (same relationship as a real
  # module's own versions.tf).
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0"
    }
  }
}

# This fixture exists only to be grepped by check-no-forbidden-types.sh
# (kitty-specs WP11 T049) and is never applied or planned (C-002).
resource "aws_vpc" "fixture" {
  # checkov:skip=CKV2_AWS_11:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV2_AWS_12:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  cidr_block = "10.0.0.0/16"
}
