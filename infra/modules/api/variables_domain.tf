# variables_domain.tf — inputs for the regional custom domains and their
# ACM certificate (domain.tf). Split out of variables.tf/variables_gateway.tf
# once those reached NFR-008's 200-line ceiling; see those files' own
# headers for why this module already splits concerns across files rather
# than directories. Research R5 (superseded 2026-11-30): api.<domain> and
# mcp.<domain> are this module's own regional custom domains, reached
# directly — CloudFront is not in front of the API — so both inputs below
# come from WP09 per environment; never a literal domain here (C-005).

variable "api_domain_name" {
  type        = string
  description = "Regional custom domain for the api function, e.g. api.<domain> (ARCHITECTURE §20, line 298). WP09 supplies the real value per environment; never a literal here (C-005)."
  validation {
    condition     = can(regex("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$", var.api_domain_name))
    error_message = "api_domain_name must be a valid DNS hostname (e.g. api.example.com)."
  }
}

variable "mcp_domain_name" {
  type        = string
  description = "Regional custom domain for the mcp function, e.g. mcp.<domain> (ARCHITECTURE §20, line 298). WP09 supplies the real value per environment; never a literal here (C-005)."
  validation {
    condition     = can(regex("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$", var.mcp_domain_name))
    error_message = "mcp_domain_name must be a valid DNS hostname (e.g. mcp.example.com)."
  }
}

variable "acm_validation_timeout_minutes" {
  type        = number
  description = "Minutes aws_acm_certificate_validation.gateway (domain.tf) waits for ACM to report the certificate ISSUED, after WP06's DNS validation records have propagated and resolve. Default 30: ACM's own documentation gives DNS validation up to roughly 30 minutes end to end — tighter than the provider's own 75m default for this resource (hashicorp/aws v6.74.0, internal/service/acm/certificate_validation.go), chosen so a stuck validation fails sooner and more explainably than waiting out the full 75m. If this expires, the apply fails with a timeout that reads like an ACM fault but is almost always still-propagating DNS, not a certificate problem — raise it rather than re-running blindly."
  default     = 30
  validation {
    condition     = var.acm_validation_timeout_minutes > 0
    error_message = "acm_validation_timeout_minutes must be a positive number."
  }
}
