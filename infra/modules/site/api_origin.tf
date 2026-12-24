# api_origin.tf — the two API paths the site distribution serves (v1-64, v1-67): GET /v1/public/countries, the live
# country-page figures, and GET /v1/public/coverage, the live Coverage page figures. Each is fetched by the page from
# the site's own address and cached here for the hours the API's Cache-Control says (6 h). The origin and the behavior are dynamic blocks in cloudfront.tf driven by these locals,
# because that file is at NFR-008's 200-line ceiling and both must sit inside the distribution resource.
#
# The origin is api.<domain>, the API's regional custom domain: the default execute-api endpoint is disabled
# (infra/modules/api/variables_gateway.tf), and a custom origin without an origin request policy sends the origin's own
# name as Host, which is what the custom domain answers to. No origin shield, no origin request policy (no viewer
# header, cookie or query string reaches the API, so the dev gate's Authorization never does either), no new function
# and no new distribution: nothing here is a paid feature.

variable "api_origin_domain" {
  type        = string
  description = "The API's regional custom domain (api.<domain>), used as a second origin for the two exact paths /v1/public/countries and /v1/public/coverage. Null (the default) adds no origin and no behavior, so an environment can opt out. Never a URL and never a request value."
  default     = null

  validation {
    condition     = var.api_origin_domain == null || can(regex(local.hostname_regex, var.api_origin_domain))
    error_message = "api_origin_domain must be null or a valid DNS hostname with no scheme (e.g. api.example.com)."
  }
}

locals {
  api_origin_id = "api"
  # The exact paths the distribution serves from the API, never a wildcard or /v1/*: each is one public aggregate route.
  api_public_paths = ["/v1/public/countries", "/v1/public/coverage"]
  api_origins      = var.api_origin_domain == null ? {} : { (local.api_origin_id) = var.api_origin_domain }
  api_behaviors    = var.api_origin_domain == null ? {} : { for p in local.api_public_paths : p => local.api_origin_id }
  api_error_codes  = var.api_origin_domain == null ? [] : [500, 502, 503, 504]
}

# AWS's managed policy: honours the origin's Cache-Control max-age, and keys on no cookie, query string or header.
data "aws_cloudfront_cache_policy" "caching_optimized" {
  provider = aws.us_east_1

  name = "Managed-CachingOptimized"
}
