# rds.tf — planted positive control for check-no-forbidden-types.sh's
# RDS rule (kitty-specs WP11 T049): a managed relational database
# instance. This mission uses Neon (infra/modules/data), never RDS
# (C-004).
terraform {
  required_version = "~> 1.17.2"
}

# This fixture exists only to be grepped by check-no-forbidden-types.sh
# (kitty-specs WP11 T049) and is never applied or planned (C-002).
resource "aws_db_instance" "fixture" {
  # checkov:skip=CKV_AWS_161:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_293:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_353:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_157:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_129:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_226:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_118:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_16:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV2_AWS_60:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  # checkov:skip=CKV2_AWS_30:fixture only, never applied/planned (C-002). Review by 2027-05-30.
  identifier        = "tl-fixture-db"
  allocated_storage = 10
  engine            = "postgres"
  instance_class    = "db.t3.micro"
}
