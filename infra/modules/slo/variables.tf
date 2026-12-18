# variables.tf — inputs for the SLO metric filters, alarms and dashboard
# (v1-34). The two switches default to false: nothing here exists, or costs
# anything, until the maintainer approves it (infra/COSTS.md).

variable "alarms_enabled" {
  type        = bool
  description = "Creates the three log metric filters and the three SLO alarms. Default false: expected cost US$0 inside the free tiers, pending the maintainer's approval (infra/COSTS.md)."
  default     = false
}

variable "dashboard_enabled" {
  type        = bool
  description = "Creates the one SLO dashboard. Separate from alarms_enabled because a dashboard is up to US$3 a month once the 3 free ones in the account are used. Default false, pending the maintainer's approval (infra/COSTS.md)."
  default     = false
}

variable "name_prefix" {
  type        = string
  description = "Resource name prefix for this environment, no trailing separator (\"tl-dev\" or \"tl-prod\"). Also the last part of the metric namespace, so dev and prod stay apart when they share an AWS account."
}

variable "region" {
  type        = string
  description = "AWS region the dashboard's widgets read metrics from (the region of the log groups)."
}

variable "alarm_topic_arn" {
  type        = string
  description = "SNS topic ARN every SLO alarm notifies (the cost module's alerts topic, reused: no new topic)."
}

variable "mcp_log_group_name" {
  type        = string
  description = "Name of the mcp function's log group, where the \"mcp tool call\" line is written."
}

variable "ingest_log_group_name" {
  type        = string
  description = "Name of the ingest function's log group, where the \"ingest run finished\" line is written."
}

variable "ingest_max_duration_s" {
  type        = number
  description = "SLO 1 alarm threshold: the daily ingest run must finish within this many seconds. PROVISIONAL: set from 14 days of dev and prod data (docs/SLO.md)."
  default     = 3600

  validation {
    condition     = var.ingest_max_duration_s > 0
    error_message = "ingest_max_duration_s must be positive."
  }
}

variable "list_new_jobs_p95_ms" {
  type        = number
  description = "SLO 2 alarm threshold: the hourly p95 of list_new_jobs, in milliseconds. PROVISIONAL: set from 14 days of dev and prod data (docs/SLO.md)."
  default     = 2000

  validation {
    condition     = var.list_new_jobs_p95_ms > 0
    error_message = "list_new_jobs_p95_ms must be positive."
  }
}

variable "sources_failed_pct" {
  type        = number
  description = "SLO 3 alarm threshold: the share of sources that failed in one run, in percent (0 to 100). PROVISIONAL: set from 14 days of dev and prod data (docs/SLO.md)."
  default     = 25

  validation {
    condition     = var.sources_failed_pct >= 0 && var.sources_failed_pct <= 100
    error_message = "sources_failed_pct must be between 0 and 100."
  }
}

variable "tags" {
  type        = map(string)
  description = "Tags applied to every taggable resource (the alarms)."
  default     = {}
}
