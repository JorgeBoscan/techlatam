# variables_sitelogs.tf — the site-log pipeline's inputs (v1-24, gate 1): the
# daily sitestats function and how long raw logs live. Identical in both roots
# (infra/envs/parity-check.sh); no ingest-style dev/prod split because the
# function is cheap and counts only.

variable "sitestats_schedule_expression" {
  type        = string
  description = "EventBridge schedule expression for the daily site-log summary. It summarises the previous UTC day, so it runs after midnight UTC."
  default     = "cron(30 3 * * ? *)"

  validation {
    condition     = length(trimspace(var.sitestats_schedule_expression)) > 0
    error_message = "sitestats_schedule_expression must not be empty."
  }
}

variable "sitestats_memory_size" {
  type        = number
  description = "Memory (MB) for the sitestats function (gate 1: 256)."
  default     = 256

  validation {
    condition     = var.sitestats_memory_size >= 128 && var.sitestats_memory_size <= 10240
    error_message = "sitestats_memory_size must be between 128 and 10240 MB (Lambda's own limits)."
  }
}

variable "sitestats_timeout" {
  type        = number
  description = "Timeout (seconds) for one sitestats run (gate 1: 120)."
  default     = 120

  validation {
    condition     = var.sitestats_timeout > 0 && var.sitestats_timeout <= 900
    error_message = "sitestats_timeout must be between 1 and 900 seconds (Lambda's own ceiling)."
  }
}

variable "site_log_expiry_days" {
  type        = number
  description = "Days before a raw site access log is deleted (gate 1 and privacy policy §7: 3). Feeds both the bucket lifecycle and the function's SITE_LOGS_EXPIRY_DAYS."
  default     = 3

  validation {
    condition     = var.site_log_expiry_days >= 1 && var.site_log_expiry_days <= 7 && var.site_log_expiry_days == floor(var.site_log_expiry_days)
    error_message = "site_log_expiry_days must be a whole number of days between 1 and 7."
  }
}
