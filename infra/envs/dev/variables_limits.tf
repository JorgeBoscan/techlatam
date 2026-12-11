# variables_limits.tf — concurrency, throttling, retention, size and
# schedule inputs (dev environment). Split out of variables.tf once that
# file reached NFR-008's 200-line ceiling (infra/modules/README.md's Size
# section sanctions this move). Every default below is dev's own value
# from data-model.md's Environment table / research.md R10 — none of
# these are user-supplied secrets, so a real default belongs here, not
# in example.tfvars (T040 only lists variables with NO default).
#
# Reserved concurrency: api 5, mcp 3 and ingest 1. Dev's api, mcp and gateway
# values were raised in v0-33 (docs/DECISIONS.md, 2026-12-09), superseding
# research R10's 2 / 1; ingest keeps R10's 1. Ingest runs on AWS now
# (docs/DECISIONS.md, 2026-12-05); a second invocation while one is running
# is throttled.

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
  description = "Gateway stage default steady-state rate limit, req/s. v0-33, DECISIONS 2026-12-09: 10, like prod, because a signed-in page sends up to 4 calls at once plus a retry (research R10's 5 throttled a page load)."
  default     = 10

  validation {
    condition     = var.throttling_rate_limit > 0
    error_message = "throttling_rate_limit must be a positive number."
  }
}

variable "throttling_burst_limit" {
  type        = number
  description = "Gateway stage default burst limit. v0-33, DECISIONS 2026-12-09: 20, like prod, so one page load's calls and their retries fit in the burst."
  default     = 20

  validation {
    condition     = var.throttling_burst_limit > 0
    error_message = "throttling_burst_limit must be a positive number."
  }
}

variable "api_reserved_concurrent_executions" {
  type        = number
  description = "Reserved concurrency ceiling for the api function (v0-33, DECISIONS 2026-12-09: 5 in dev, 10 in prod). Dev's 5 covers a page's 4 simultaneous calls plus a retry."
  default     = 5

  validation {
    condition     = var.api_reserved_concurrent_executions == -1 || var.api_reserved_concurrent_executions >= 0
    error_message = "api_reserved_concurrent_executions must be -1 (no reservation), zero (never run) or a positive integer."
  }
}

variable "mcp_reserved_concurrent_executions" {
  type        = number
  description = "Reserved concurrency ceiling for the mcp function (v1-04, DECISIONS 2026-12-11: 10 in dev and prod). The MCP transport is stateless with JSON responses, so each tool call is one invocation; 10 covers an assistant's 6 parallel calls plus headroom. A throttled invocation is answered 503 by API Gateway."
  default     = 10

  validation {
    condition     = var.mcp_reserved_concurrent_executions == -1 || var.mcp_reserved_concurrent_executions >= 0
    error_message = "mcp_reserved_concurrent_executions must be -1 (no reservation), zero (never run) or a positive integer."
  }
}

variable "ingest_reserved_concurrent_executions" {
  type        = number
  description = "Reserved concurrency ceiling for the ingest function (research R10: 1 in both dev and prod)."
  default     = 1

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
  description = "Timeout (seconds) for the api function, strictly under the gateway's ~30s ceiling (ARCHITECTURE §1). This composition's own default, equal in both environments. 29, the most the gateway allows. The one source of the CV route's limits: passed as API_TIMEOUT_SECONDS, the route's write deadline is 1s under it and the CV read's budget 3s under that (internal/httpapi CVTimeouts)."
  default     = 29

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
  description = "Timeout (seconds) for one ingest collection run, bounded by Lambda's own 900s ceiling (ARCHITECTURE §6.2: most runs finish in seconds to a couple of minutes). This default is the ceiling (15 minutes): a company's own task_timeout (at most 10m, for a big Workday tenant that reads one detail per posting) must fit inside one run (docs/DECISIONS.md, 2026-12-05). The next step past it is the Fargate task §6.2 names, not a larger number."
  default     = 900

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

variable "ai_monthly_budget_usd" {
  type        = number
  description = "The global monthly AI budget in USD that every AI call checks first (ARCHITECTURE §16). The API's AI_MONTHLY_BUDGET_USD."
  default     = 3

  validation {
    condition     = var.ai_monthly_budget_usd > 0
    error_message = "ai_monthly_budget_usd must be positive."
  }
}

variable "profile_cv_cooldown_days" {
  type        = number
  description = "Days between CV replacements (1-365; cmd/api and cmd/mcp requiredSettings: PROFILE_CV_COOLDOWN_DAYS)."
  default     = 30

  validation {
    condition     = var.profile_cv_cooldown_days >= 1 && var.profile_cv_cooldown_days <= 365
    error_message = "profile_cv_cooldown_days must be between 1 and 365."
  }
}

variable "profile_correction_window_hours" {
  type        = number
  description = "Hours in which a profile can be corrected (0-168; PROFILE_CORRECTION_WINDOW_HOURS)."
  default     = 24

  validation {
    condition     = var.profile_correction_window_hours >= 0 && var.profile_correction_window_hours <= 168
    error_message = "profile_correction_window_hours must be between 0 and 168."
  }
}
