# variables_gateway.tf — inputs for the HTTP API's stage, throttling and
# access-log retention (main.tf). Split out of variables.tf once that file
# reached NFR-008's 200-line ceiling; infra/modules/README.md's Size
# section sanctions this exact move ("split into more files"), and this
# module already splits the resources role the same way across main.tf,
# functions.tf and iam.tf. No ceiling or literal belongs in main.tf
# directly (root AGENTS.md; C-005); WP09 supplies the real values per
# environment (research R10).

variable "throttling_rate_limit" {
  type        = number
  description = "Stage-level default steady-state rate limit (req/s), ARCHITECTURE §16 (\"start ~10 req/s\"). Applies to any route with no tighter route_settings."
  validation {
    condition     = var.throttling_rate_limit > 0
    error_message = "throttling_rate_limit must be a positive number."
  }
}

variable "throttling_burst_limit" {
  type        = number
  description = "Stage-level default burst limit, ARCHITECTURE §16 (\"small burst\"). Applies to any route with no tighter route_settings."
  validation {
    condition     = var.throttling_burst_limit > 0
    error_message = "throttling_burst_limit must be a positive number."
  }
}

variable "mcp_route_throttling_rate_limit" {
  type        = number
  description = "Per-route rate limit for ANY /mcp. ARCHITECTURE §1's ~30s ceiling makes this route the one most likely to hold a connection, so it is the throttling candidate for a tighter limit. Null falls back to the stage default."
  default     = null
  validation {
    condition     = var.mcp_route_throttling_rate_limit == null || var.mcp_route_throttling_rate_limit > 0
    error_message = "mcp_route_throttling_rate_limit must be a positive number when set."
  }
}

variable "mcp_route_throttling_burst_limit" {
  type        = number
  description = "Per-route burst limit for ANY /mcp. Null falls back to the stage default."
  default     = null
  validation {
    condition     = var.mcp_route_throttling_burst_limit == null || var.mcp_route_throttling_burst_limit > 0
    error_message = "mcp_route_throttling_burst_limit must be a positive number when set."
  }
}

variable "access_log_retention_in_days" {
  type        = number
  description = "Retention (days) for the stage's access-log group. No default: WP09 supplies 14 for dev, 30 for prod (research R10) — unset retention keeps logs forever (cost and privacy)."
  validation {
    condition     = var.access_log_retention_in_days > 0
    error_message = "access_log_retention_in_days must be a positive number."
  }
}

# --- Day-6 default-endpoint switch and CORS (research R5, superseded) ----

variable "disable_default_endpoint" {
  type        = bool
  description = <<-EOT
    Whether the gateway's default execute-api endpoint is disabled.
    Defaults to false (ENABLED): the two regional custom domains
    (domain.tf) must be applied and DNS-verified first, because disabling
    this endpoint before that happens leaves the API unreachable by
    anything (ARCHITECTURE §16: "disabled once the custom domain works" —
    the disable is conditional on the custom domain existing). The
    maintainer flips this to true on day 6, once api.<domain> and
    mcp.<domain> are confirmed working. Never hardcode true in main.tf.
  EOT
  default     = false
}

variable "cors_allowed_origins" {
  type        = list(string)
  description = "Origins allowed to call this API cross-origin (ARCHITECTURE §20: the website's own origin, e.g. https://<domain>). Required, no default — a real domain is never a literal in this module (C-005). Never \"*\": with allow_credentials it is rejected by browsers outright, and without it it is still wider than the one known caller."
  validation {
    condition     = length(var.cors_allowed_origins) > 0 && !contains(var.cors_allowed_origins, "*")
    error_message = "cors_allowed_origins must name at least one explicit origin and must never contain \"*\"."
  }
}

variable "cors_allow_credentials" {
  type        = bool
  description = "CORS allow-credentials flag. Default false: auth here is a bearer token (Cognito JWT or personal token) in the Authorization header, never a cookie, so the browser never sends `credentials: \"include\"` and this gateway never needs to echo it back. Set true only if a future caller genuinely needs cookie-based auth across origins."
  default     = false
}

variable "cors_allowed_methods" {
  type        = list(string)
  description = "HTTP methods the CORS preflight allows. Default matches every verb /api/openapi.yaml actually defines (GET, POST, PUT, PATCH, DELETE) plus OPTIONS for the preflight request itself — not a wildcard, so a method the API never serves cannot be waved through a browser's preflight check."
  default     = ["GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"]
}

variable "cors_allowed_headers" {
  type        = list(string)
  description = "Request headers the CORS preflight allows. `authorization` carries the bearer token (minimum required); `content-type` is needed because the JSON bodies this API reads are not a CORS \"simple\" content type, so a cross-origin POST/PUT/PATCH would otherwise fail preflight."
  default     = ["authorization", "content-type"]
}

variable "cors_max_age" {
  type        = number
  description = "Seconds the browser may cache a non-simple CORS preflight response before sending another OPTIONS request. Default 300 (5 minutes): browsers cap this well below 86400s regardless, so 300 is a conservative floor, not a real ceiling."
  default     = 300
  validation {
    condition     = var.cors_max_age >= 0
    error_message = "cors_max_age must not be negative."
  }
}
