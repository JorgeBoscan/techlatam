# variables_coverage.tf — the throttle on GET /v1/public/coverage alone (modules/api/coverage.tf). The site's
# CloudFront cache answers visitors; this bounds the calls that skip it. No client address is stored (PRD privacy).

variable "coverage_route_throttling_rate_limit" {
  type        = number
  description = "Steady-state rate limit (req/s) of the public coverage route alone. v1-67, DECISIONS 2026-12-24: 1."
  default     = 1

  validation {
    condition     = var.coverage_route_throttling_rate_limit > 0
    error_message = "coverage_route_throttling_rate_limit must be a positive number."
  }
}

variable "coverage_route_throttling_burst_limit" {
  type        = number
  description = "Burst limit of the public coverage route alone. v1-67, DECISIONS 2026-12-24: 5."
  default     = 5

  validation {
    condition     = var.coverage_route_throttling_burst_limit > 0
    error_message = "coverage_route_throttling_burst_limit must be a positive number."
  }
}
