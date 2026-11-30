# outputs.tf — values the follow-on infrastructure mission can reference
# (prod environment)
#
# Only `name_prefix` is declared: it is a real, computed value (see
# locals in main.tf), not a resource attribute. No other output exists
# yet because no resource exists yet to expose one — per T043, an output
# with nothing behind it is omitted rather than stubbed with a literal.

output "name_prefix" {
  description = "Resource name prefix for this environment (tl-dev-* or tl-prod-*), per ARCHITECTURE §20.5."
  value       = local.name_prefix
}
