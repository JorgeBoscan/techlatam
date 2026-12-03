# domain.tf — the regional ACM certificate and the two api./mcp. custom
# domains (research R5, superseded on 2026-11-30 by the maintainer; T009
# steps 5 and 7). CloudFront is not in front of this API: an authenticated
# JSON API gains nothing from edge caching, and disable_execute_api_endpoint
# makes API Gateway reject any request whose Host is the execute-api
# hostname — exactly the Host CloudFront sends to a custom origin, with no
# way to override it. Removing CloudFront from the API's path removes that
# cause by construction instead of working around it.
#
# One certificate, not two: api.<domain> and mcp.<domain> are the same
# service's two surfaces in the same environment, always deployed and
# rotated together, so one certificate with mcp.<domain> as a subject
# alternative name means one DNS validation round (one set of records for
# WP06 to create) instead of two, and one renewal to track instead of two.
#
# Default (regional) provider, not the aws.us_east_1 alias: a regional API
# Gateway custom domain's certificate must be issued in the API's own
# region (us-east-2), and infra/modules/README.md's Region section reserves
# the us_east_1 alias for CloudFront/global services only — passing this
# certificate through that alias would fail at apply time, since ACM
# certificates are regional resources and an API Gateway regional domain
# cannot reference a certificate issued in a different region.
resource "aws_acm_certificate" "gateway" {
  domain_name               = var.api_domain_name
  subject_alternative_names = [var.mcp_domain_name]
  validation_method         = "DNS"
  tags                      = var.tags

  # Issuing the replacement before destroying the one in use means a
  # rotation never leaves a window with no valid certificate attached to
  # either aws_apigatewayv2_domain_name below.
  lifecycle {
    create_before_destroy = true
  }
}

# --- DNS validation: records are an output, waiting for them is not -----
# This module does not take a Route 53 zone id or create any DNS record.
# WP06's site/DNS module already owns the shared zone and record creation
# (research R5's ownership note) and already takes the zone as an input;
# giving this module its own zone id and Route53 write permission would
# duplicate that capability and create exactly the "WP06 must not duplicate
# them" risk the brief calls out. `certificate_validation_records` below
# carries every input WP06 needs (domain, record name, type, value) to
# create the CNAME records in the shared zone.
#
# Waiting for ACM to report those records as ISSUED is a different concern
# from creating them, and this module does own that wait:
# aws_acm_certificate_validation.gateway below takes no zone id and creates
# no record of its own — it only blocks `apply` until ACM reports ISSUED.
# Without it, aws_apigatewayv2_domain_name.api/.mcp depend only on the
# certificate *existing* (PENDING_VALIDATION, issued seconds earlier in the
# same apply), and API Gateway rejects a non-issued certificate outright,
# so the apply would error on both domain names before ever reaching the
# two api_mapping resources below. With it, both domain_name_configuration
# blocks reference aws_acm_certificate_validation.gateway.certificate_arn
# instead of the certificate's own arn, so Terraform's graph makes "issued"
# the actual precondition, not just "created".
#
# The one consequence this adds: the wait fails by timeout, not silently,
# if WP06's validation records are not wired into the same root (R5's
# ownership note already requires that they are) — a timeout naming the
# missing records is a far better failure than an unexplained
# BadRequestException on the domain names three resources down.
resource "aws_acm_certificate_validation" "gateway" {
  certificate_arn = aws_acm_certificate.gateway.arn
  validation_record_fqdns = [
    for dvo in aws_acm_certificate.gateway.domain_validation_options : dvo.resource_record_name
  ]

  # DNS propagation plus ACM's own validation polling interval; ACM itself
  # typically issues within a few minutes of the record resolving, but
  # propagation across resolvers is the variable part, and ACM's own
  # documentation gives DNS validation up to roughly 30 minutes end to end
  # — shorter than this resource's own 75m provider default (hashicorp/aws
  # v6.74.0, internal/service/acm/certificate_validation.go; confirmed
  # against that tag, not its docs). An input
  # (var.acm_validation_timeout_minutes, variables_domain.tf), not a
  # literal, like every other tunable in this module: WP09 supplies the
  # real value per environment if 30m ever proves wrong for one of them.
  # Explicit rather than the provider's own 75m default so a stuck
  # validation times out and names the problem sooner, in a bounded and
  # explainable window, instead of running the full 75m before failing
  # anyway; if it does expire, the failure surfaces as a Terraform timeout
  # that reads like an ACM fault but is almost always still-propagating
  # DNS, not a certificate problem — see variables_domain.tf's description
  # for the same note.
  timeouts {
    create = "${var.acm_validation_timeout_minutes}m"
  }
}

# --- api.<domain> ----------------------------------------------------------

resource "aws_apigatewayv2_domain_name" "api" {
  domain_name = var.api_domain_name

  domain_name_configuration {
    certificate_arn = aws_acm_certificate_validation.gateway.certificate_arn
    endpoint_type   = "REGIONAL"
    security_policy = "TLS_1_2"
  }

  tags = var.tags
}

resource "aws_apigatewayv2_api_mapping" "api" {
  api_id      = aws_apigatewayv2_api.this.id
  domain_name = aws_apigatewayv2_domain_name.api.id
  stage       = aws_apigatewayv2_stage.this.id
}

# --- mcp.<domain> -----------------------------------------------------------

resource "aws_apigatewayv2_domain_name" "mcp" {
  domain_name = var.mcp_domain_name

  domain_name_configuration {
    certificate_arn = aws_acm_certificate_validation.gateway.certificate_arn
    endpoint_type   = "REGIONAL"
    security_policy = "TLS_1_2"
  }

  tags = var.tags
}

resource "aws_apigatewayv2_api_mapping" "mcp" {
  api_id      = aws_apigatewayv2_api.this.id
  domain_name = aws_apigatewayv2_domain_name.mcp.id
  stage       = aws_apigatewayv2_stage.this.id
}
