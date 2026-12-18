# variables_observability.tf — tracing and SLO switches and thresholds (v1-34).
# Every switch is off by default: each is a cost pending the maintainer's
# approval (infra/COSTS.md). Identical in both roots (parity-check.sh).

variable "tracing_enabled" {
  type        = bool
  description = "Switches X-Ray active tracing on the api, mcp and ingest functions (Lambda tracing mode, TRACING_ENABLED, and the trace-writing permission). Default false: expected US$0 inside the 100,000 free traces a month, pending the maintainer's approval (infra/COSTS.md)."
  default     = false
}

variable "slo_alarms_enabled" {
  type        = bool
  description = "Creates the three SLO log metric filters and the three SLO alarms (docs/SLO.md). Default false: expected US$0 inside the free tiers, pending the maintainer's approval (infra/COSTS.md)."
  default     = false
}

variable "slo_dashboard_enabled" {
  type        = bool
  description = "Creates the one SLO dashboard. Its own switch because it is up to US$3 a month once the 3 free dashboards in the account are used. Default false, pending the maintainer's approval (infra/COSTS.md)."
  default     = false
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
