# variables_countries.tf — the throttle on GET /v1/public/countries alone (modules/api/countries.tf). The site's
# CloudFront cache answers visitors; this bounds the calls that skip it. No client address is stored (PRD privacy).

variable "countries_route_throttling_rate_limit" {
  type        = number
  description = "Steady-state rate limit (req/s) of the public countries route alone. v1-64, DECISIONS 2026-12-24: 1."
  default     = 1

  validation {
    condition     = var.countries_route_throttling_rate_limit > 0
    error_message = "countries_route_throttling_rate_limit must be a positive number."
  }
}

variable "countries_route_throttling_burst_limit" {
  type        = number
  description = "Burst limit of the public countries route alone. v1-64, DECISIONS 2026-12-24: 5."
  default     = 5

  validation {
    condition     = var.countries_route_throttling_burst_limit > 0
    error_message = "countries_route_throttling_burst_limit must be a positive number."
  }
}
