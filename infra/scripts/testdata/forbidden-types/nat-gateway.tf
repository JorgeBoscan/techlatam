# nat-gateway.tf — planted positive control for check-no-forbidden-types.sh's
# NAT_GATEWAY rule (kitty-specs WP11 T049). A paid, always-provisioned
# resource no requirement in this mission names (C-004, infra/AGENTS.md).
terraform {
  required_version = "~> 1.17.2"
}

resource "aws_nat_gateway" "fixture" {
  allocation_id = "eipalloc-00000000000000000"
  subnet_id     = "subnet-00000000000000000"
}
