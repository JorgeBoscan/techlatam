# variables.tf — inputs for the site-log pipeline: the log bucket, the
# CloudFront standard-logging-v2 delivery and the daily sitestats function
# (v1-24). Every limit is an input, never a literal in main.tf/delivery.tf.

variable "name_prefix" {
  type        = string
  description = "Resource name prefix for this environment, no trailing separator (\"tl-dev\" or \"tl-prod\")."
}

variable "tags" {
  type        = map(string)
  description = "Tags carrying at minimum the environment and the mission that created it, applied to every taggable resource."
  default     = {}
}

variable "distribution_arn" {
  type        = string
  description = "ARN of the site's CloudFront distribution (the site module's distribution_arn); the delivery source logs this one resource."
}

variable "site_host" {
  type        = string
  description = "The site's own public host name (no scheme, no path). The summary function drops it from the referrer list."
}

variable "log_expiry_days" {
  type        = number
  description = "Days before every raw log object is deleted. The one source for both the bucket's lifecycle expiration and the sitestats function's SITE_LOGS_EXPIRY_DAYS, so the two cannot drift (privacy policy §7 states this number)."
  validation {
    condition     = var.log_expiry_days >= 1 && var.log_expiry_days <= 7 && var.log_expiry_days == floor(var.log_expiry_days)
    error_message = "log_expiry_days must be a whole number of days between 1 and 7."
  }
}

variable "log_prefix" {
  type        = string
  description = "Key prefix under which the delivery writes (ends with a slash). The sitestats function reads only under this prefix (SITE_LOGS_PREFIX); the keys are <prefix><distribution id>/yyyy/MM/dd/<file>."
  default     = "site-logs/"
  validation {
    condition     = can(regex("^[a-z0-9-]+/$", var.log_prefix))
    error_message = "log_prefix must be lower-case letters, digits and hyphens followed by one slash, for example \"site-logs/\"."
  }
}

variable "schedule_expression" {
  type        = string
  description = "EventBridge schedule expression for the daily summary run. It summarises the previous UTC day, so it runs after midnight UTC."
  validation {
    condition     = length(trimspace(var.schedule_expression)) > 0
    error_message = "schedule_expression must not be empty."
  }
}

variable "schedule_enabled" {
  type        = bool
  description = "Manual lever for pausing the summary schedule (sets the EventBridge rule's state to DISABLED)."
  default     = true
}

variable "memory_size" {
  type        = number
  description = "Memory (MB) for the sitestats function."
  validation {
    condition     = var.memory_size >= 128 && var.memory_size <= 10240
    error_message = "memory_size must be between 128 and 10240 MB (Lambda's own limits)."
  }
}

variable "timeout" {
  type        = number
  description = "Timeout (seconds) for one summary run, bounded by Lambda's own 900 s ceiling."
  validation {
    condition     = var.timeout > 0 && var.timeout <= 900
    error_message = "timeout must be between 1 and 900 seconds (Lambda's own ceiling)."
  }
}

variable "log_retention_in_days" {
  type        = number
  description = "Retention (days) for the sitestats function's own log group."
  validation {
    condition     = var.log_retention_in_days > 0
    error_message = "log_retention_in_days must be a positive number."
  }
}

variable "parameter_arns" {
  type        = list(string)
  description = "SSM parameter ARNs the sitestats role may read: the pooled database URL only. Never a wildcard."
}

variable "kms_key_arn" {
  type        = string
  description = "KMS key ARN the SecureString parameters in parameter_arns use, only if an explicit (non-AWS-managed) key is in play. Null grants no kms:Decrypt statement."
  default     = null
}

variable "environment_variables" {
  type        = map(string)
  description = "Extra sitestats env vars (log level, the database parameter's name). Never a secret value. The module's own keys (SITE_LOGS_BUCKET, SITE_LOGS_PREFIX, SITE_HOST, SITE_LOGS_EXPIRY_DAYS, AWS_BUDGET_NAME, AWS_ACCOUNT_ID) always win over these."
  default     = {}
}

variable "alarm_topic_arn" {
  type        = string
  description = "SNS topic ARN the Errors alarm notifies when a summary run fails (the cost module's alerts topic, reused)."
}

variable "budget_name" {
  type        = string
  description = "Name of the one AWS budget the daily spend snapshot reads this month's spend from (DescribeBudget, read-only; AGENTS.md outbound exception 4), from the cost module's output. Empty leaves out the IAM statement and the two env vars, and no AWS spend row is recorded. Never a wildcard."
  default     = ""
  validation {
    condition     = var.budget_name == "" || (!strcontains(var.budget_name, "*") && !strcontains(var.budget_name, ":") && !strcontains(var.budget_name, "\\"))
    error_message = "budget_name must be one budget's literal name: no wildcard, colon or backslash."
  }
}
