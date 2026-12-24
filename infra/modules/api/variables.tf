# variables.tf — inputs for the api/mcp functions, their IAM and logging.
# Gateway/stage/throttle inputs live in variables_gateway.tf instead (this
# file was at NFR-008's 200-line ceiling; infra/modules/README.md's Size
# section sanctions splitting a file that reaches it, the same way this
# module already splits main.tf's resources across main.tf/functions.tf/
# iam.tf). Every ceiling and parameter ARN below is an input, never a
# literal in main.tf/functions.tf/iam.tf (root AGENTS.md: "no hardcoded
# behaviour that belongs in configuration"; C-005). WP09 supplies the real
# values per environment (research R10). See README.md for the adapter
# contract and the drift boundary these inputs sit inside.

variable "name_prefix" {
  type        = string
  description = "Resource name prefix for this environment, no trailing separator (\"tl-dev\" or \"tl-prod\"). Every resource composes its name from this plus \"-\"."
}

variable "tags" {
  type        = map(string)
  description = "Tags carrying at minimum the environment and the mission that created it, applied to every taggable resource."
  default     = {}
}

variable "web_adapter_layer_arn" {
  type        = string
  description = "Version-pinned ARN of the AWS-published Lambda Web Adapter layer, arm64 build, for this region (e.g. arn:aws:lambda:us-east-2:753240598075:layer:LambdaAdapterLayerArm64:30 — see README.md). Attached to both functions via `layers`. Account 753240598075 is AWS's own published account for this layer: public and documented, not a leaked identifier (C-005)."
  validation {
    condition     = can(regex("^arn:aws:lambda:[a-z0-9-]+:753240598075:layer:[A-Za-z0-9_-]+:[0-9]+$", var.web_adapter_layer_arn))
    error_message = "web_adapter_layer_arn must be a layer ARN published by the AWS Lambda Web Adapter's publisher account (753240598075) — a look-alike layer in any other account is rejected here (research R4's residual gap, made mechanical)."
  }
}

variable "api_port" {
  type        = number
  description = "Loopback port the api function's net/http server listens on (cmd/api/main.go binds :$API_PORT). Sets both API_PORT and the adapter's AWS_LWA_PORT to this value."
  default     = 8080
  validation {
    condition     = var.api_port > 0 && var.api_port <= 65535
    error_message = "api_port must be a valid TCP port (1-65535)."
  }
}

variable "api_memory_size" {
  type        = number
  description = "Memory (MB) for the api function."
  validation {
    condition     = var.api_memory_size >= 128 && var.api_memory_size <= 10240
    error_message = "api_memory_size must be between 128 and 10240 MB (Lambda's own limits)."
  }
}

variable "api_timeout" {
  type        = number
  description = "Timeout (seconds), strictly under the gateway's ~30s hard request ceiling (ARCHITECTURE §1) — a larger value would promise a capability the gateway can never honour."
  validation {
    condition     = var.api_timeout > 0 && var.api_timeout <= 29
    error_message = "api_timeout must be between 1 and 29 seconds, strictly under API Gateway's ~30s ceiling."
  }
}

variable "api_reserved_concurrent_executions" {
  type        = number
  description = "Reserved concurrency ceiling (FR-004, NFR-003; research R10: prod 10, dev 2; -1 means no reservation, dev only until the account limit allows one, docs/DECISIONS.md 2026-12-03 — the kill switch's pause step lowers prod to ~2, so 10 leaves that headroom meaningful)."
  validation {
    condition     = var.api_reserved_concurrent_executions == -1 || var.api_reserved_concurrent_executions >= 0
    error_message = "api_reserved_concurrent_executions must be -1 (no reservation), zero (never run) or a positive integer."
  }
}

variable "api_log_retention_in_days" {
  type        = number
  description = "Retention (days) for the api function's log group. No default: WP09 supplies 14 for dev, 30 for prod (research R10)."
  validation {
    condition     = var.api_log_retention_in_days > 0
    error_message = "api_log_retention_in_days must be a positive number."
  }
}

variable "api_parameter_arns" {
  type        = list(string)
  description = "SSM parameter ARNs the api role may read (ssm:GetParameter/GetParameters) — exactly what this function uses, from the data module's outputs. Empty leaves the statement out. Never a wildcard (FR-008, C-005)."
}

variable "api_kms_key_arn" {
  type        = string
  description = "KMS key ARN the SecureString parameters in api_parameter_arns use, only if an explicit (non-AWS-managed) key is in play. Null grants no kms:Decrypt statement."
  default     = null
}

variable "cognito_user_pool_arn" {
  type        = string
  description = "ARN of the one Cognito user pool the api role may sign users out of and delete users from (account deletion, v0-19). Never a wildcard."
  validation {
    condition     = can(regex("^arn:aws:cognito-idp:", var.cognito_user_pool_arn)) && !strcontains(var.cognito_user_pool_arn, "*")
    error_message = "cognito_user_pool_arn must be a Cognito user pool ARN (arn:aws:cognito-idp:...) with no wildcard."
  }
}

variable "api_environment_variables" {
  type        = map(string)
  description = "Extra api function env vars: LOG_LEVEL, DATABASE_URL_PARAMETER (the pooled parameter's ARN; the API reads the value itself at start-up), AUTH_MODE (always aws on Lambda), COGNITO_USER_POOL_ID, COGNITO_APP_CLIENT_ID and ID_TOKEN_TTL_MINUTES (not secrets). Never a secret value or a connection string (C-006). Merged with, and cannot override, API_PORT/AWS_LWA_PORT."
  default     = {}
}

variable "mcp_port" {
  type        = number
  description = "Loopback port the mcp function's net/http server listens on (cmd/mcp reads MCP_PORT). Sets both MCP_PORT and the adapter's AWS_LWA_PORT to this value, after the caller's settings. MCP_URL is not set here: it is the public address, passed by the caller."
  default     = 8081
  validation {
    condition     = var.mcp_port > 0 && var.mcp_port <= 65535
    error_message = "mcp_port must be a valid TCP port (1-65535)."
  }
}

variable "mcp_memory_size" {
  type        = number
  description = "Memory (MB) for the mcp function."
  validation {
    condition     = var.mcp_memory_size >= 128 && var.mcp_memory_size <= 10240
    error_message = "mcp_memory_size must be between 128 and 10240 MB (Lambda's own limits)."
  }
}

variable "mcp_timeout" {
  type        = number
  description = "Timeout (seconds), strictly under the gateway's ~30s hard request ceiling (ARCHITECTURE §1): MCP tools must stay short request/response calls, a property this module cannot enforce but does not contradict."
  validation {
    condition     = var.mcp_timeout > 0 && var.mcp_timeout <= 29
    error_message = "mcp_timeout must be between 1 and 29 seconds, strictly under API Gateway's ~30s ceiling."
  }
}

variable "mcp_reserved_concurrent_executions" {
  type        = number
  description = "Reserved concurrency ceiling (FR-004, NFR-003; research R10: prod 5, dev 1; -1 means no reservation, dev only until the account limit allows one, docs/DECISIONS.md 2026-12-03)."
  validation {
    condition     = var.mcp_reserved_concurrent_executions == -1 || var.mcp_reserved_concurrent_executions >= 0
    error_message = "mcp_reserved_concurrent_executions must be -1 (no reservation), zero (never run) or a positive integer."
  }
}

variable "mcp_log_retention_in_days" {
  type        = number
  description = "Retention (days) for the mcp function's log group. No default: WP09 supplies 14 for dev, 30 for prod (research R10)."
  validation {
    condition     = var.mcp_log_retention_in_days > 0
    error_message = "mcp_log_retention_in_days must be a positive number."
  }
}

variable "mcp_parameter_arns" {
  type        = list(string)
  description = "SSM parameter ARNs the mcp role may read (ssm:GetParameter/GetParameters) — exactly what this function uses, from the data module's outputs. Both environments pass the one pooled database parameter (MCP opens a Postgres pool since v0-04). Empty leaves the statement out. Never a wildcard (FR-008, C-005)."
}

variable "mcp_kms_key_arn" {
  type        = string
  description = "KMS key ARN the SecureString parameters in mcp_parameter_arns use, only if an explicit (non-AWS-managed) key is in play. Null grants no kms:Decrypt statement."
  default     = null
}

variable "mcp_environment_variables" {
  type        = map(string)
  description = "Extra mcp function env vars: AUTH_MODE, MCP_URL (the public address, of which only the hostname is used), DATABASE_URL_PARAMETER (the pooled parameter's ARN; read by the server at start-up), and the two PROFILE_* limits. Never a secret value (C-006). Merged with, and cannot override, MCP_PORT/AWS_LWA_PORT."
  default     = {}
}

variable "budget_name" {
  type        = string
  description = "Name of the one AWS budget the API reads this month's spend from (DescribeBudget, read-only; AGENTS.md outbound exception 4), from the cost module's output. Empty leaves out the IAM statement and the two env vars, and the admin overview shows the AWS total as unavailable. Never a wildcard."
  default     = ""
  validation {
    condition     = var.budget_name == "" || (!strcontains(var.budget_name, "*") && !strcontains(var.budget_name, ":") && !strcontains(var.budget_name, "\\"))
    error_message = "budget_name must be one budget's literal name: no wildcard, colon or backslash."
  }
}

variable "ingest_function_arn" {
  type        = string
  description = "ARN of the ingest function the api role may invoke asynchronously, for an admin's one-source re-run (v1-21, AGENTS.md outbound exception 7). That one function only, never a wildcard."
  validation {
    condition     = can(regex("^arn:aws[a-z-]*:lambda:[a-z0-9-]+:[0-9]{12}:function:[A-Za-z0-9_-]+$", var.ingest_function_arn))
    error_message = "ingest_function_arn must be the ARN of one Lambda function (no wildcard, no version or alias)."
  }
}

variable "ingest_function_name" {
  type        = string
  description = "Name of the ingest function, handed to the api function as INGEST_FUNCTION_NAME (the name, never a URL)."
  validation {
    condition     = can(regex("^[A-Za-z0-9_-]{1,64}$", var.ingest_function_name))
    error_message = "ingest_function_name must be a Lambda function name."
  }
}

variable "tracing_enabled" {
  type        = bool
  description = "Switches the Go tracer on the api and mcp functions (not airank): TRACING_ENABLED=true and the xray:Put* statement on the two roles. The Lambda tracing mode is always PassThrough (v1-65). Default false; with it on, trace roots are capped by trace_monthly_cap (infra/COSTS.md)."
  default     = false
}

variable "trace_monthly_cap" {
  type        = number
  description = "TRACE_MONTHLY_CAP on the api and mcp functions: the hard cap on trace roots a month for this environment, counted in its database (v1-65). 40,000 in each of two environments stays inside X-Ray's free 100,000 recorded traces a month (infra/COSTS.md). 0 means no traces."
  default     = 40000
  validation {
    condition     = var.trace_monthly_cap >= 0 && var.trace_monthly_cap <= 40000 && var.trace_monthly_cap == floor(var.trace_monthly_cap)
    error_message = "trace_monthly_cap must be a whole number from 0 to 40000 (the free X-Ray allowance split over two environments, infra/COSTS.md)."
  }
}
