# variables_countries.tf — the throttle on GET /v1/public/countries (countries.tf, main.tf). The site's CloudFront
# cache answers almost every visitor; this bounds the calls that skip it, with no client address stored.

variable "countries_route_throttling_rate_limit" {
  type        = number
  description = "Steady-state rate limit (req/s) of GET /v1/public/countries alone. The edge cache serves visitors, so a few requests a second is already generous."
  default     = 1
  validation {
    condition     = var.countries_route_throttling_rate_limit > 0
    error_message = "countries_route_throttling_rate_limit must be a positive number."
  }
}

variable "countries_route_throttling_burst_limit" {
  type        = number
  description = "Burst limit of GET /v1/public/countries alone."
  default     = 5
  validation {
    condition     = var.countries_route_throttling_burst_limit > 0
    error_message = "countries_route_throttling_burst_limit must be a positive number."
  }
}
