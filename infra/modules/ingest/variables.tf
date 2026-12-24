# variables.tf — inputs for the ingest function, its schedule, IAM and
# logging. Every ceiling, expression and parameter ARN below is an input,
# never a literal in main.tf/iam.tf (root AGENTS.md: "no hardcoded
# behaviour that belongs in configuration"; C-005). WP09 supplies the real
# values per environment (research R10). See README.md for why this
# module carries no adapter layer and no public invocation path.

variable "name_prefix" {
  type        = string
  description = "Resource name prefix for this environment, no trailing separator (\"tl-dev\" or \"tl-prod\"). Every resource composes its name from this plus \"-\"."
}

variable "tags" {
  type        = map(string)
  description = "Tags carrying at minimum the environment and the mission that created it, applied to every taggable resource."
  default     = {}
}

variable "schedule_expression" {
  type        = string
  description = "EventBridge schedule expression (a rate(...) or cron(...) string) for the daily collection run (FR-005, ARCHITECTURE §6.2). Governs how often third-party sources in §6.1 are contacted, so dev and prod must be free to differ (research R10: a less frequent dev schedule) — never a literal in main.tf."
  validation {
    condition     = length(trimspace(var.schedule_expression)) > 0
    error_message = "schedule_expression must not be empty."
  }
}

variable "schedule_enabled" {
  type        = bool
  description = "Manual lever for pausing the schedule without destroying the function or its state (sets the EventBridge rule's state to DISABLED). This is NOT the spend kill switch (ARCHITECTURE §16's AWS Budgets automation, out of scope here per C-008) — it is an operational switch for a human to use directly."
  default     = true
}

variable "memory_size" {
  type        = number
  description = "Memory (MB) for the ingest function."
  validation {
    condition     = var.memory_size >= 128 && var.memory_size <= 10240
    error_message = "memory_size must be between 128 and 10240 MB (Lambda's own limits)."
  }
}

variable "timeout" {
  type        = number
  description = "Timeout (seconds) for one collection run, bounded by Lambda's own 900s (15-minute) ceiling (ARCHITECTURE §6.2: \"~100 companies + a few job boards finish in seconds to a couple of minutes\", with headroom up to that cap). A run that outgrows this ceiling is a signal to move to the scheduled Fargate task §6.2 already names, not to raise this value indefinitely."
  validation {
    condition     = var.timeout > 0 && var.timeout <= 900
    error_message = "timeout must be between 1 and 900 seconds (Lambda's own ceiling)."
  }
}

variable "reserved_concurrent_executions" {
  type        = number
  description = "Reserved concurrency ceiling (FR-005, NFR-003; research R10: 1 in both dev and prod; -1 means no reservation, dev only until the account limit allows one, docs/DECISIONS.md 2026-12-03). A ceiling of 1 means an overlapping invocation is throttled, not queued — deliberate protection for the third-party sources in §6, not a defect to raise away."
  validation {
    condition     = var.reserved_concurrent_executions == -1 || var.reserved_concurrent_executions >= 0
    error_message = "reserved_concurrent_executions must be -1 (no reservation), zero (never run) or a positive integer."
  }
}

variable "log_retention_in_days" {
  type        = number
  description = "Retention (days) for the ingest function's log group. No default: WP09 supplies 14 for dev, 30 for prod (research R10)."
  validation {
    condition     = var.log_retention_in_days > 0
    error_message = "log_retention_in_days must be a positive number."
  }
}

variable "parameter_arns" {
  type        = list(string)
  description = "SSM parameter ARNs the ingest role may read (ssm:GetParameter/GetParameters) — exactly what this function uses, from WP02's data module outputs via WP09. Never a wildcard (FR-008, C-005)."
}

variable "kms_key_arn" {
  type        = string
  description = "KMS key ARN the SecureString parameters in parameter_arns use, only if an explicit (non-AWS-managed) key is in play. Null grants no kms:Decrypt statement."
  default     = null
}

variable "environment_variables" {
  type        = map(string)
  description = "ingest function env vars: environment name, SSM parameter paths it reads. Never a secret value (C-006) — it reads the parameter itself at runtime. No module-owned key here (no adapter layer), so nothing a caller sets here can be overridden out from under this module (see main.tf)."
  default     = {}
}

variable "alarm_topic_arn" {
  type        = string
  description = "SNS topic ARN the Errors alarm notifies when an ingest invocation fails (the cost module's alerts topic, reused: no new topic). The topic must let cloudwatch.amazonaws.com publish."
}

variable "tracing_enabled" {
  type        = bool
  description = "Switches the Go tracer on the ingest function: TRACING_ENABLED=true and the xray:Put* statement on its role. The Lambda tracing mode is always PassThrough (v1-65). Default false; with it on, trace roots are capped by trace_monthly_cap (infra/COSTS.md)."
  default     = false
}

variable "trace_monthly_cap" {
  type        = number
  description = "TRACE_MONTHLY_CAP on the ingest function: the hard cap on trace roots a month for this environment, counted in its database (v1-65). 40,000 in each of two environments stays inside X-Ray's free 100,000 recorded traces a month (infra/COSTS.md). 0 means no traces."
  default     = 40000
  validation {
    condition     = var.trace_monthly_cap >= 0 && var.trace_monthly_cap <= 40000 && var.trace_monthly_cap == floor(var.trace_monthly_cap)
    error_message = "trace_monthly_cap must be a whole number from 0 to 40000 (the free X-Ray allowance split over two environments, infra/COSTS.md)."
  }
}
