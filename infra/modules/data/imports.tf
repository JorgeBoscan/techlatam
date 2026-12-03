# imports.tf — the entire Neon adoption surface for this module in one
# file (T005 step 3), so a reviewer can see it on one screen.
#
# Every `id` below is composed entirely from variables (C-005): no literal
# project, branch or endpoint identifier appears anywhere in this module.
# The composite id formats (`project_id`, `project_id/branch_id`,
# `project_id/endpoint_id`) match the neon provider's own import
# documentation for each resource type.
#
# These blocks are declarative: writing one states intent for a future
# `terraform plan`, it does not run one (C-002). A plan that proposes to
# CREATE any of the three resources, instead of importing it, means one of
# these identifiers is wrong (see the comment above `resource "neon_project"
# "this"` in main.tf) — fix it before anyone applies. This cannot be
# verified offline (research.md R6); do not try to prove it with a plan.

import {
  to = neon_project.this
  id = var.neon_project_id
}

import {
  to = neon_branch.this
  id = "${var.neon_project_id}/${var.neon_branch_id}"
}

import {
  to = neon_endpoint.this
  id = "${var.neon_project_id}/${var.neon_endpoint_id}"
}
