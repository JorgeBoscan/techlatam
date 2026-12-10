# outputs.tf — values WP08 (the deploy role), WP09 (environment wiring)
# and WP10 (the deploy workflow) read from this module. Never a secret,
# a connection string or an insecure_value (C-006) — an S3 ARN, a
# CloudFront id and a DNS validation FQDN are none of those.

output "bucket_name" {
  description = "Name of the site bucket. Consumer: WP10's deploy workflow, to upload the static export."
  value       = aws_s3_bucket.site.id
}

output "bucket_arn" {
  description = "ARN of the site bucket. Consumer: WP08's deploy role, to scope its upload permission to exactly this bucket."
  value       = aws_s3_bucket.site.arn
}

output "distribution_id" {
  description = "Id of the site distribution. Consumer: WP10's deploy workflow, to call create-invalidation after an upload."
  value       = aws_cloudfront_distribution.site.id
}

output "distribution_arn" {
  description = "ARN of the site distribution. Consumer: WP08's deploy role, to scope its invalidation permission to exactly this distribution."
  value       = aws_cloudfront_distribution.site.arn
}

output "distribution_domain_name" {
  description = "The distribution's own CloudFront domain name (the *.cloudfront.net hostname). Not the public hostname (var.public_hostname/the alias records in dns.tf) — this is the target those records alias to, and is also useful on its own before DNS is delegated."
  value       = aws_cloudfront_distribution.site.domain_name
}

# --- Ordering: WP09 needs these FQDNs, not just the records existing -------
#
# WP03's and WP05's own aws_acm_certificate_validation resources wait on
# validation_record_fqdns built from their OWN certificate's
# domain_validation_options — nothing in either module's graph makes
# that wait depend on this module actually having created the matching
# Route 53 records first (README.md's "WP03's certificate wait" section
# states the mechanism). This module cannot add that edge from here: it
# would need a reference INTO another module's resource, which Terraform
# does not allow. What it can do is expose the records' own FQDNs so
# WP09's environment root can add an explicit depends_on from the api
# (and, in prod, auth) module call onto these outputs.

output "api_certificate_validation_record_fqdns" {
  description = "FQDNs of the Route 53 records this module created for WP03's regional certificate (dns.tf's api_certificate_validation resource). Consumer: WP09, to add depends_on = [site module's these records] on the api module call, so WP03's own validation wait is not racing DNS propagation against its own timeout."
  value       = [for r in aws_route53_record.api_certificate_validation : r.fqdn]
}

output "auth_certificate_validation_record_fqdns" {
  description = "FQDNs of the Route 53 records this module created for WP05's prod-only Cognito custom-domain certificate (dns.tf's auth_certificate_validation resource) — empty list in dev, where var.auth_certificate_validation_records is itself empty. Consumer: WP09, same reason as api_certificate_validation_record_fqdns above, for the auth module call."
  value       = [for r in aws_route53_record.auth_certificate_validation : r.fqdn]
}

output "trailing_slash_function_code" {
  description = "The CloudFront Function's code. With the dev gate off it is functions/trailing-slash.js byte for byte; with it on it holds only the credential's SHA-256, never the password. Consumer: the environment roots' tests."
  value       = aws_cloudfront_function.trailing_slash.code
}

output "custom_response_headers" {
  description = "The custom headers the response-headers policy adds, as \"Name: value\" strings: [\"X-Robots-Tag: noindex, nofollow\"] with the dev gate on, empty (as in prod) with it off. Consumer: the environment roots' tests."
  value = flatten([
    for c in aws_cloudfront_response_headers_policy.site.custom_headers_config : [for i in c.items : "${i.header}: ${i.value}"]
  ])
}

output "apex_record_fqdn" {
  description = "FQDN of the apex A record (public_hostname -> the distribution). Cognito creates a custom domain only once the parent domain's A record exists, so the environment roots pass this to infra/modules/auth's parent_domain_ready, which makes the Cognito domain wait for the record. Used for ordering only."
  value       = aws_route53_record.site_a.fqdn
}
