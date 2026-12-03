# variables_limits.tf — concurrency, throttling, retention, size and
# schedule inputs (dev environment). Split out of variables.tf once that
# file reached NFR-008's 200-line ceiling (infra/modules/README.md's Size
# section sanctions this move). Every default below is dev's own value
# from data-model.md's Environment table / research.md R10 — none of
# these are user-supplied secrets, so a real default belongs here, not
# in example.tfvars (T040 only lists variables with NO default).
#
# Exception: the three reserved-concurrency defaults are -1 (no
# reservation) while the AWS account's concurrency limit is too low to
# reserve any. Restore api 2, mcp 1, ingest 1 as soon as the limit is at
# least 104 (dev alone) or 120 (dev plus prod); see docs/DECISIONS.md,
# 2026-12-03. Prod never takes this exception.

variable "log_retention_in_days" {
  type        = number
  description = "Retention (days) for every function's and the gateway's log groups (research R10: 14 in dev, 30 in prod). One value, not three near-duplicate variables, because this mission keeps api/mcp/ingest/access-log retention equal within one environment."
  default     = 14

  validation {
    condition     = var.log_retention_in_days > 0
    error_message = "log_retention_in_days must be a positive number."
  }
}

variable "throttling_rate_limit" {
  type        = number
  description = "Gateway stage default steady-state rate limit, req/s (data-model.md: dev strictly lower than prod)."
  default     = 5

  validation {
    condition     = var.throttling_rate_limit > 0
    error_message = "throttling_rate_limit must be a positive number."
  }
}

variable "throttling_burst_limit" {
  type        = number
  description = "Gateway stage default burst limit (data-model.md: dev strictly lower than prod)."
  default     = 10

  validation {
    condition     = var.throttling_burst_limit > 0
    error_message = "throttling_burst_limit must be a positive number."
  }
}

variable "api_reserved_concurrent_executions" {
  type        = number
  description = "Reserved concurrency ceiling for the api function (research R10: 2 in dev, 10 in prod; -1, no reservation, for now — see the top of this file)."
  default     = -1

  validation {
    condition     = var.api_reserved_concurrent_executions == -1 || var.api_reserved_concurrent_executions >= 0
    error_message = "api_reserved_concurrent_executions must be -1 (no reservation), zero (never run) or a positive integer."
  }
}

variable "mcp_reserved_concurrent_executions" {
  type        = number
  description = "Reserved concurrency ceiling for the mcp function (research R10: 1 in dev, 5 in prod; -1, no reservation, for now — see the top of this file)."
  default     = -1

  validation {
    condition     = var.mcp_reserved_concurrent_executions == -1 || var.mcp_reserved_concurrent_executions >= 0
    error_message = "mcp_reserved_concurrent_executions must be -1 (no reservation), zero (never run) or a positive integer."
  }
}

variable "ingest_reserved_concurrent_executions" {
  type        = number
  description = "Reserved concurrency ceiling for the ingest function (research R10: 1 in both dev and prod; -1, no reservation, for now — see the top of this file)."
  default     = -1

  validation {
    condition     = var.ingest_reserved_concurrent_executions == -1 || var.ingest_reserved_concurrent_executions >= 0
    error_message = "ingest_reserved_concurrent_executions must be -1 (no reservation), zero (never run) or a positive integer."
  }
}

variable "api_memory_size" {
  type        = number
  description = "Memory (MB) for the api function. Not a data-model.md or research.md value — this mission's Environment/R10 tables name only concurrency and throttling as differing by environment; memory is this composition's own reasonable default, equal in both environments on purpose (see WP09 handover note)."
  default     = 512

  validation {
    condition     = var.api_memory_size >= 128 && var.api_memory_size <= 10240
    error_message = "api_memory_size must be between 128 and 10240 MB (Lambda's own limits)."
  }
}

variable "mcp_memory_size" {
  type        = number
  description = "Memory (MB) for the mcp function. Same reasoning as api_memory_size's description."
  default     = 512

  validation {
    condition     = var.mcp_memory_size >= 128 && var.mcp_memory_size <= 10240
    error_message = "mcp_memory_size must be between 128 and 10240 MB (Lambda's own limits)."
  }
}

variable "ingest_memory_size" {
  type        = number
  description = "Memory (MB) for the ingest function. Same reasoning as api_memory_size's description."
  default     = 512

  validation {
    condition     = var.ingest_memory_size >= 128 && var.ingest_memory_size <= 10240
    error_message = "ingest_memory_size must be between 128 and 10240 MB (Lambda's own limits)."
  }
}

variable "api_timeout" {
  type        = number
  description = "Timeout (seconds) for the api function, strictly under the gateway's ~30s ceiling (ARCHITECTURE §1). This composition's own default, equal in both environments."
  default     = 10

  validation {
    condition     = var.api_timeout > 0 && var.api_timeout <= 29
    error_message = "api_timeout must be between 1 and 29 seconds, strictly under API Gateway's ~30s ceiling."
  }
}

variable "mcp_timeout" {
  type        = number
  description = "Timeout (seconds) for the mcp function, strictly under the gateway's ~30s ceiling (ARCHITECTURE §1). Higher than api_timeout's default: MCP tool calls are the ones most likely to hold a connection (infra/modules/api/variables_gateway.tf's mcp_route_throttling_rate_limit comment), while still staying under the 29s validation ceiling."
  default     = 25

  validation {
    condition     = var.mcp_timeout > 0 && var.mcp_timeout <= 29
    error_message = "mcp_timeout must be between 1 and 29 seconds, strictly under API Gateway's ~30s ceiling."
  }
}

variable "ingest_timeout" {
  type        = number
  description = "Timeout (seconds) for one ingest collection run, bounded by Lambda's own 900s ceiling (ARCHITECTURE §6.2: most runs finish in seconds to a couple of minutes). This default (5 minutes) leaves headroom without maxing out the ceiling."
  default     = 300

  validation {
    condition     = var.ingest_timeout > 0 && var.ingest_timeout <= 900
    error_message = "ingest_timeout must be between 1 and 900 seconds (Lambda's own ceiling)."
  }
}

variable "ingest_schedule_expression" {
  type        = string
  description = "EventBridge schedule expression for the daily collection run (ARCHITECTURE §6.2). Dev runs less often than prod on purpose (ARCHITECTURE §6: contacting every source as often in dev as prod burns through the same per-source rate limits for no product benefit)."
  default     = "rate(3 days)"

  validation {
    condition     = length(trimspace(var.ingest_schedule_expression)) > 0
    error_message = "ingest_schedule_expression must not be empty."
  }
}

variable "budget_thresholds" {
  type        = list(number)
  description = "The two monthly spend thresholds in USD, ascending (ARCHITECTURE §16/§20.4: US$5, US$10). Identical in both environments (data-model.md's Environment table)."
  default     = [5, 10]

  validation {
    condition     = length(var.budget_thresholds) == 2 && var.budget_thresholds[0] < var.budget_thresholds[1]
    error_message = "budget_thresholds must have exactly two strictly ascending, positive entries."
  }
}
