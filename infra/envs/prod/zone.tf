# zone.tf — the one hosted zone this mission creates (T038 step 3).
#
# Prod owns the shared Route 53 hosted zone (data-model.md's Environment
# table: "Hosted zone | reads prod's | owns it"); dev's environment root
# reads this zone's id as a variable instead of creating its own (the
# hosted-zone ownership asymmetry — infra/envs/parity-check.sh allowlists
# it by name). This is the one approved paid resource in this
# composition (US$0.50/month, docs/ARCHITECTURE.md §20.7's cost table;
# C-007 — no second hosted zone is ever created from this mission).
#
# Two consumers of the outputs below: modules.tf's "site" module call
# (zone_id, for every DNS record this mission creates) and the
# maintainer (zone_name_servers, to point the registrar at this zone —
# infra/RUNBOOK.md, WP12, one-time step).
#
# Route 53 is one of the three resource classes infra/modules/README.md's
# Region section reserves for the aws.us_east_1 alias (C-009) — a hosted
# zone is not regional the way a certificate or a distribution is, but
# this mission's convention puts every Route 53 resource on the alias
# anyway, with no exception, so this bare resource follows the same rule
# every module's own Route 53 resources follow.
resource "aws_route53_zone" "shared" {
  provider = aws.us_east_1

  name = var.public_hostname
  tags = local.tags

  # checkov:skip=CKV2_AWS_38:DNSSEC needs its own KMS key (~US$1/month) — the same C-007 decision infra/modules/site/README.md already documents for this zone's records ("No DNSSEC... excluded by the same C-007 decision"); not re-litigated here, just applied to the zone itself. Review by 2027-05-30.
  # checkov:skip=CKV2_AWS_39:Query logging needs its own CloudWatch log group destination and is not named by any requirement this mission covers; adding one widens the resource surface for no requirement this composition needs (C-007). Review by 2027-05-30.
}
