# outputs.tf — the pool id, its ARN, the app client id, the hosted domain
# (T021 step 4) and — only in prod — what WP06's site/DNS module needs to
# point auth.<domain> at Cognito's own CloudFront distribution and to
# validate the custom domain's certificate (domain.tf). Nothing else: no
# client secret, no parameter value, no insecure_value, no
# nonsensitive(...) unwrap (C-006, and the sharper edge WP02's review
# found — see infra/modules/data/README.md). A caller that needs the
# Google client secret reads the same SSM parameter this module read; it
# does not receive it as an output.

output "user_pool_id" {
  description = "Identifier of the Cognito user pool."
  value       = aws_cognito_user_pool.this.id
}

output "id_token_validity_minutes" {
  description = "Lifetime of the app client's ID tokens, in minutes (the client's id_token_validity; its units are minutes). The API's account-deletion tombstone must outlive it (ID_TOKEN_TTL_MINUTES)."
  value       = aws_cognito_user_pool_client.web.id_token_validity
}

output "user_pool_arn" {
  description = "ARN of the Cognito user pool."
  value       = aws_cognito_user_pool.this.arn
}

output "app_client_id" {
  description = "Client id of the web app client (no secret — see client.tf's generate_secret comment)."
  value       = aws_cognito_user_pool_client.web.id
}

output "hosted_domain" {
  description = <<-EOT
    The pool's hosted sign-in hostname — the input the Google OAuth
    client's redirect URI needs: https://<hosted_domain>/oauth2/idpresponse
    (ARCHITECTURE §20.3; README.md's chicken-and-egg section names this
    output explicitly). Its SHAPE depends on the environment: when
    var.custom_domain_name is set (prod), this is that custom hostname
    directly, e.g. "auth.techlatam.dev". When it is null (dev), this
    composes the default Cognito prefix hostname,
    <prefix>.auth.<region>.amazoncognito.com, from the same inputs the
    pool domain resource is built from (its `domain` is
    "<name_prefix>-auth"). Both are composed from inputs, never read from
    aws_cognito_user_pool_domain.this: the site distribution's CSP takes
    this output, and the pool domain must wait for the apex record the
    distribution's alias record provides (domain.tf), so reading the
    resource here would be a dependency cycle. Re-reading this output
    after every environment's redirect-URI step is required (T023's
    ordering loop), not optional — the two environments' values are
    shaped differently, not just valued differently.
  EOT
  value = (
    var.custom_domain_name != null
    ? var.custom_domain_name
    : "${var.name_prefix}-auth.auth.${var.region}.amazoncognito.com"
  )
}

# --- Prod only: the custom domain's DNS inputs for WP06 --------------------
# Both outputs below are meaningful only when var.custom_domain_name is
# set. In dev (prefix domain), Cognito returns empty strings for these
# attributes — harmless, since dev never calls WP06 with them, but
# callers should gate on custom_domain_name being non-null rather than on
# these being non-empty.

output "custom_domain_cloudfront_distribution" {
  description = "Domain name of the CloudFront distribution Cognito manages for the custom domain (empty in dev, where the pool uses a prefix domain instead). Consumer: WP06's site/DNS module, to alias auth.<domain> to it."
  value       = aws_cognito_user_pool_domain.this.cloudfront_distribution
}

output "custom_domain_cloudfront_distribution_zone_id" {
  description = "Hosted zone id of the CloudFront distribution above (empty in dev). Consumer: WP06's site/DNS module, for the same alias record's zone_id."
  value       = aws_cognito_user_pool_domain.this.cloudfront_distribution_zone_id
}

output "custom_domain_certificate_validation_records" {
  description = <<-EOT
    DNS validation record for the custom domain's certificate (domain.tf),
    keyed by domain name like WP03's equivalent api module output — empty
    map in dev, where no certificate is created at all. Consumer: WP06's
    site/DNS module, which already owns the shared zone and record
    creation; this module creates no record itself (same ownership split
    research R5 draws for WP03's regional certificate). Not a secret
    (C-006): a DNS validation record is a public record, meant to be
    published.
  EOT
  value = var.custom_domain_name == null ? {} : {
    for dvo in aws_acm_certificate.custom_domain[0].domain_validation_options : dvo.domain_name => {
      name   = dvo.resource_record_name
      type   = dvo.resource_record_type
      record = dvo.resource_record_value
    }
  }
}
