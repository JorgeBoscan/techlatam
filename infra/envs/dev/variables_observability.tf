# variables_observability.tf — tracing and SLO switches and thresholds (v1-34).
# Every switch is off by default: each is a cost pending the maintainer's
# approval (infra/COSTS.md). Identical in both roots (parity-check.sh).

variable "tracing_enabled" {
  type        = bool
  description = "Switches the Go tracer on the api, mcp and ingest functions (TRACING_ENABLED and the trace-writing permission); the Lambda tracing mode is always PassThrough. Default false. With it on, trace roots are capped by trace_monthly_cap, so the cost stays US$0 (infra/COSTS.md)."
  default     = false
}

variable "trace_monthly_cap" {
  type        = number
  description = "The hard cap on trace roots a month for this environment, counted in its database (TRACE_MONTHLY_CAP on api, mcp and ingest). 40,000 in each of two environments stays inside X-Ray's free 100,000 recorded traces a month (infra/COSTS.md); 0 means no traces."
  default     = 40000
  validation {
    condition     = var.trace_monthly_cap >= 0 && var.trace_monthly_cap <= 40000 && var.trace_monthly_cap == floor(var.trace_monthly_cap)
    error_message = "trace_monthly_cap must be a whole number from 0 to 40000 (the free X-Ray allowance split over two environments, infra/COSTS.md)."
  }
}

variable "slo_alarms_enabled" {
  type        = bool
  description = "Creates the three SLO log metric filters and the three SLO alarms (docs/SLO.md). Dev never has them (v1-65): true is refused, so the account's 10 free alarms stay for prod (infra/COSTS.md)."
  default     = false
  validation {
    condition     = var.slo_alarms_enabled == false
    error_message = "slo_alarms_enabled must stay false in dev: SLO alarms exist only in prod (infra/COSTS.md)."
  }
}

variable "slo_ingest_max_duration_s" {
  type        = number
  description = "SLO 1 alarm threshold, seconds: the daily ingest run must finish within this. PROVISIONAL: set from 14 days of data (docs/SLO.md)."
  default     = 3600
}

variable "slo_list_new_jobs_p95_ms" {
  type        = number
  description = "SLO 2 alarm threshold, milliseconds: the hourly p95 of list_new_jobs. PROVISIONAL: set from 14 days of data (docs/SLO.md)."
  default     = 2000
}

variable "slo_sources_failed_pct" {
  type        = number
  description = "SLO 3 alarm threshold, percent: the share of sources failed in one ingest run. PROVISIONAL: set from 14 days of data (docs/SLO.md)."
  default     = 25
}
