# variables.tf — every input this module reads. No literal domain, zone
# id or account id anywhere in this module (C-005): every one of those
# is an input, supplied per environment by WP09. Every validation below
# follows infra/envs/dev/variables.tf's pattern (infra/modules/README.md).

variable "name_prefix" {
  type        = string
  description = "Resource name prefix for this environment, no trailing separator (\"tl-dev\" or \"tl-prod\"). Every resource composes its name from this plus \"-\"."
}

variable "tags" {
  type        = map(string)
  description = "Tags carrying at minimum the environment and the mission that created it, applied to every taggable resource."
  default     = {}
}

# --- The hostname shape every variable below validates against, and the
# strict default CSP (cloudfront.tf's response-headers policy) built
# from the hostnames below rather than hardcoded, since a variable's own
# default cannot reference another variable. ------------------------------
locals {
  hostname_regex = "^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$"

  # 'self' everywhere except connect-src, which also allows the two
  # gateway hostnames the browser calls cross-origin (research R5
  # rewrite — see var.content_security_policy's description) and the one
  # Cognito hosted-sign-in hostname the browser's token exchange posts to
  # (var.cognito_domain_name: exactly that host, never a wildcard like
  # *.amazoncognito.com). No other third-party host anywhere (the
  # charter guardrail).
  default_content_security_policy = join("; ", [
    "default-src 'self'",
    "script-src 'self'",
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data:",
    "font-src 'self'",
    "connect-src 'self' https://${var.api_domain_name} https://${var.mcp_domain_name} https://${var.cognito_domain_name}",
    "frame-ancestors 'none'",
    "base-uri 'self'",
    "form-action 'self'",
    "object-src 'none'",
  ])

  content_security_policy = coalesce(var.content_security_policy, local.default_content_security_policy)
}

variable "public_hostname" {
  type        = string
  description = "This environment's own site hostname, e.g. \"techlatam.dev\" (prod) or \"dev.techlatam.dev\" (dev) — ARCHITECTURE §20, line 298. Covered by the certificate (cloudfront.tf), aliased by the distribution, and the name of the alias record in dns.tf. Never a literal here (C-005); WP09 supplies the real value per environment."

  validation {
    condition     = can(regex(local.hostname_regex, var.public_hostname))
    error_message = "public_hostname must be a valid DNS hostname with no scheme and no trailing slash (e.g. techlatam.dev)."
  }
}

variable "hosted_zone_id" {
  type        = string
  description = "Id of the shared Route 53 hosted zone every record in dns.tf is created in. Taken as an input, never looked up by name and never created here: prod's environment root owns the zone (an aws_route53_zone resource lives there, not in this module), dev's environment root reads the same zone id (research.md's Route 53 decision: one shared zone at US$0.50/month). This module does not and must not care who owns it."

  validation {
    condition     = can(regex("^Z[A-Z0-9]+$", var.hosted_zone_id))
    error_message = "hosted_zone_id must look like a Route 53 hosted zone id (starts with \"Z\", e.g. Z1D633PJN98FT9)."
  }
}

variable "content_security_policy" {
  type        = string
  description = <<-EOT
    The Content-Security-Policy value attached to the default behaviour
    (cloudfront.tf). Null (the default) builds a strict policy from
    var.public_hostname/var.api_domain_name/var.mcp_domain_name/
    var.cognito_domain_name — 'self'
    everywhere except connect-src, which also allows the two gateway
    hostnames and the one Cognito hosted-sign-in hostname this
    environment's browser calls cross-origin (research
    R5: the API has no CloudFront in front of it, so the browser calling
    it is cross-origin by construction, not same-origin as the
    superseded design assumed). An explicit (non-null) value lets the
    website mission tighten the policy without changing this module —
    never loosen it for convenience (ARCHITECTURE §16, the charter
    guardrail: nothing else can read the contact details the browser
    holds). Rejecting an explicit empty string, while still allowing
    null, is deliberate: null means "use the strict default", "" would
    mean "no CSP at all", which this module never allows silently.
  EOT
  default     = null

  validation {
    condition     = var.content_security_policy == null || length(var.content_security_policy) > 0
    error_message = "content_security_policy must not be an empty string when set; leave it unset (null) to use this module's strict default."
  }
}

# --- api.<domain> (research R5 rewrite: a plain DNS alias, dns.tf) --------

variable "api_domain_name" {
  type        = string
  description = "The api function's regional custom domain, e.g. api.<domain> — the same literal value WP09 passes to infra/modules/api's own var.api_domain_name. This module creates the Route 53 alias record for it (dns.tf); it does not create the domain name itself."

  validation {
    condition     = can(regex(local.hostname_regex, var.api_domain_name))
    error_message = "api_domain_name must be a valid DNS hostname (e.g. api.example.com)."
  }
}

variable "api_target_domain_name" {
  type        = string
  description = "infra/modules/api's api_domain_target_domain_name output — the regional API Gateway target this module's alias record points at."
}

variable "api_target_hosted_zone_id" {
  type        = string
  description = "infra/modules/api's api_domain_hosted_zone_id output — the target's own hosted zone id (not var.hosted_zone_id, which is where the record is created, not what it points at)."
}

# --- mcp.<domain> (same shape as api.<domain>, a second gateway surface) ---

variable "mcp_domain_name" {
  type        = string
  description = "The mcp function's regional custom domain, e.g. mcp.<domain> — the same literal value WP09 passes to infra/modules/api's own var.mcp_domain_name."

  validation {
    condition     = can(regex(local.hostname_regex, var.mcp_domain_name))
    error_message = "mcp_domain_name must be a valid DNS hostname (e.g. mcp.example.com)."
  }
}

variable "cognito_domain_name" {
  type        = string
  description = "The Cognito hosted sign-in hostname (hostname only, no scheme) — infra/modules/auth's hosted_domain output. The browser's sign-in code exchange posts to it, so the default CSP's connect-src allows exactly this host. Never a wildcard: the hostname regex has no '*' in its character class."

  validation {
    condition     = can(regex(local.hostname_regex, var.cognito_domain_name))
    error_message = "cognito_domain_name must be a valid DNS hostname with no scheme (e.g. auth.example.com)."
  }
}

variable "mcp_target_domain_name" {
  type        = string
  description = "infra/modules/api's mcp_domain_target_domain_name output."
}

variable "mcp_target_hosted_zone_id" {
  type        = string
  description = "infra/modules/api's mcp_domain_hosted_zone_id output."
}

variable "api_certificate_validation_records" {
  type = map(object({
    domain_name = string
    name        = string
    type        = string
    record      = string
  }))
  description = "infra/modules/api's certificate_validation_records output, keyed by domain name, passed straight through to this module's for_each (dns.tf) — WP03's own regional certificate's DNS validation records, created in the shared zone this module owns. Not a secret (C-006): a DNS validation record is public by nature."
}

# --- auth.<domain> (prod only; null/{} together in dev) -------------------

variable "auth_domain_name" {
  type        = string
  description = "Prod's Cognito custom sign-in domain, e.g. auth.<domain> — the same literal value WP09 passes to infra/modules/auth's own var.custom_domain_name. Null in dev, which keeps Cognito's default prefix domain and needs no record here at all (research R5, ARCHITECTURE §20 line 298)."
  default     = null

  validation {
    condition     = var.auth_domain_name == null || can(regex(local.hostname_regex, var.auth_domain_name))
    error_message = "auth_domain_name must be null (dev) or a valid DNS hostname (prod, e.g. auth.example.com)."
  }
}

variable "auth_target_domain_name" {
  type        = string
  description = "infra/modules/auth's custom_domain_cloudfront_distribution output — the Cognito-managed CloudFront distribution this module's alias record points at. Must be set exactly when auth_domain_name is set, and only then."
  default     = null

  validation {
    condition     = (var.auth_domain_name == null) == (var.auth_target_domain_name == null)
    error_message = "auth_target_domain_name must be set when auth_domain_name is set, and null when it is null — the two always travel together (prod only)."
  }
}

variable "auth_target_hosted_zone_id" {
  type        = string
  description = "infra/modules/auth's custom_domain_cloudfront_distribution_zone_id output. Must be set exactly when auth_domain_name is set, and only then."
  default     = null

  validation {
    condition     = (var.auth_domain_name == null) == (var.auth_target_hosted_zone_id == null)
    error_message = "auth_target_hosted_zone_id must be set when auth_domain_name is set, and null when it is null — the two always travel together (prod only)."
  }
}

variable "auth_certificate_validation_records" {
  type = map(object({
    name   = string
    type   = string
    record = string
  }))
  description = "infra/modules/auth's custom_domain_certificate_validation_records output — empty map in dev (where that module creates no certificate at all), one entry in prod. Not a secret (C-006)."
  default     = {}
}

variable "basic_auth" {
  type = object({
    username = string
    password = string
  })
  description = "Dev-only gate, off (null) by default and never set in prod. When set, the site's CloudFront Function answers /robots.txt with Disallow: / and 401s every other request without this HTTP Basic credential, and the response-headers policy adds X-Robots-Tag: noindex, nofollow. Only the SHA-256 of the full Authorization header value reaches the function code, never the password."
  default     = null
  sensitive   = true

  validation {
    condition     = var.basic_auth == null ? true : (var.basic_auth.username != "" && !strcontains(var.basic_auth.username, ":") && length(var.basic_auth.password) >= 16)
    error_message = "basic_auth.username must be non-empty and contain no \":\", and basic_auth.password must be at least 16 characters."
  }
}
