# always-on-compute.tf — planted positive control for
# check-no-forbidden-types.sh's ALWAYS_ON_COMPUTE rule (kitty-specs WP11
# T049): a plain EC2 instance, which costs money while idle (C-004,
# FR-004's "no always-on component").
terraform {
  required_version = "~> 1.17.2"
}

# This fixture exists only to be grepped by check-no-forbidden-types.sh
# (kitty-specs WP11 T049) and is never applied or planned (C-002) — a
# resource type this mission forbids outright gets no benefit from also
# satisfying checkov's best-practice checks for it.
resource "aws_instance" "fixture" {
  # checkov:skip=CKV_AWS_79:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_126:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_135:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_8:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV2_AWS_41:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  ami           = "ami-00000000000000000"
  instance_type = "t3.micro"
}
