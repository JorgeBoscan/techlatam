# root.tftest.hcl — what this environment hands the two programs, proved with
# mocked providers and `command = plan` only: no credential, no state, no
# AWS or Neon call (spec C-002).
#
# The settings each program needs are READ FROM ITS Go SOURCE
# (cmd/<program>/main.go, `var requiredSettings`), never from a list copied
# here, so adding a setting there fails this test until Terraform sets it.
# The expected full set is the names in that list, with DATABASE_URL_PARAMETER
# standing in for config.DatabaseSource, plus the adapter's AWS_LWA_PORT: any
# other setting, or any missing or blank one, fails. Whole values are then
# checked against literal strings (AUTH_MODE, LOG_LEVEL, MCP_URL and the
# database parameter's ARN), the two roles' policies are read as text, and no
# value may look like a connection string.
#
# Setup: `terraform init -backend=false`, then `terraform test`. The three
# imported Neon resources, the certificates (whose validation records are only
# known after apply), both log groups (the policy text needs their ARNs), the
# account id and the region are replaced with fake values. Everything fake is
# a reserved-looking placeholder, never a real account, host or address.
#
# Not covered here (see check-no-private-values.sh): that no real account id,
# hostname or connection string is committed anywhere in this tree. Whether a
# real apply works is not proved offline.

mock_provider "aws" {}
mock_provider "aws" {
  alias = "us_east_1"
}
mock_provider "neon" {}
mock_provider "random" {}

variables {
  public_hostname   = "dev.example.test"
  hosted_zone_id    = "ZEXAMPLE"
  alert_email       = "alerts@example.test"
  neon_project_id   = "example-project-00000000"
  neon_branch_id    = "example-branch-00000000"
  neon_endpoint_id  = "example-endpoint-00000000"
  github_repository = "example-owner/example-repo"
  settings_repo     = "example-owner/example-settings"
}

override_resource {
  target = module.data.neon_project.this
  values = { id = "example-project-00000000" }
}
override_resource {
  target = module.data.neon_branch.this
  values = { id = "example-branch-00000000" }
}
override_resource {
  target = module.data.neon_endpoint.this
  values = { id = "example-endpoint-00000000" }
}
# The generated dev-gate password is unknown until apply; a fixed fake one lets
# the plan-time assertions read the function code that is derived from it.
override_resource {
  target          = random_password.site_basic_auth
  override_during = plan
  values          = { result = "example-fake-password-for-tests" }
}
override_data {
  target = module.data.data.aws_caller_identity.current
  values = { account_id = "000000000000" }
}
override_data {
  target = module.data.data.aws_region.current
  values = { region = "us-east-2" }
}
override_resource {
  target          = module.site.aws_acm_certificate.site
  override_during = plan
  values = {
    arn = "arn:aws:acm:us-east-2:000000000000:certificate/00000000-0000-0000-0000-00000000000a"
    domain_validation_options = [
      {
        domain_name           = "dev.example.test"
        resource_record_name  = "_a.dev.example.test."
        resource_record_type  = "CNAME"
        resource_record_value = "_b.example.test."
      },
    ]
  }
}
override_resource {
  target          = module.api.aws_acm_certificate.gateway
  override_during = plan
  values = {
    arn = "arn:aws:acm:us-east-2:000000000000:certificate/00000000-0000-0000-0000-00000000000b"
    domain_validation_options = [
      {
        domain_name           = "api.dev.example.test"
        resource_record_name  = "_a.api.dev.example.test."
        resource_record_type  = "CNAME"
        resource_record_value = "_b.example.test."
      },
      {
        domain_name           = "mcp.dev.example.test"
        resource_record_name  = "_a.mcp.dev.example.test."
        resource_record_type  = "CNAME"
        resource_record_value = "_b.example.test."
      },
    ]
  }
}
override_resource {
  target          = module.api.aws_cloudwatch_log_group.api
  override_during = plan
  values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api" }
}
override_resource {
  target          = module.api.aws_cloudwatch_log_group.airank
  override_during = plan
  values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-airank" }
}
override_resource {
  target          = module.api.aws_cloudwatch_log_group.mcp
  override_during = plan
  values          = { arn = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp" }
}
# The api module's own account and region, so the settings token's ARN (built from
# its name) is known at plan and the api role's policy text can be read.
override_data {
  target = module.api.data.aws_caller_identity.current
  values = { account_id = "000000000000" }
}
override_data {
  target = module.api.data.aws_region.current
  values = { region = "us-east-2" }
}
# The sitelogs module's own account, so the budget ARN of the sitestats role is known at plan.
override_data {
  target = module.sitelogs.data.aws_caller_identity.current
  values = { account_id = "000000000000" }
}

# A fake budget name, known at plan time: the real one is generated at apply (name_prefix), and an unknown value in
# the api's environment would make every condition that reads it unreadable.
override_resource {
  target          = module.cost.aws_budgets_budget.this
  override_during = plan
  values          = { name = "tl-dev-budget-10-example" }
}

# Fake Cognito ids, known at plan time, so the api settings can be compared
# against the auth module's outputs (never a real pool or client id).
override_resource {
  target          = module.auth.aws_cognito_user_pool.this
  override_during = plan
  values = {
    id  = "us-east-2_ExamplePooldev"
    arn = "arn:aws:cognito-idp:us-east-2:000000000000:userpool/us-east-2_ExamplePooldev"
  }
}
override_resource {
  target          = module.auth.aws_cognito_user_pool_client.web
  override_during = plan
  values          = { id = "example-client-id-dev" }
}

run "settings" {
  command = plan

  # --- api: the names come from cmd/api/main.go ---
  assert {
    condition     = length(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))) == 1 && length(module.api.api_environment_variables) > 0
    error_message = "cmd/api/main.go must contain exactly one `var requiredSettings = []string{...}` list"
  }

  # The capture above stops at the first `}`; one inside a // comment would end the list early and silently drop
  # the names after it, so a `}` followed by an indented line (more of the list) is refused.
  assert {
    condition     = length(regexall("var requiredSettings = \\[\\]string\\{[^}]*\\}\\n\\t", file("../../../cmd/api/main.go"))) == 0 && length(module.api.api_environment_variables) > 0
    error_message = "cmd/api/main.go: a `}` inside the requiredSettings list (probably in a // comment) ends the list early; remove it"
  }

  assert {
    condition     = length([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], "")) : m[0]]) >= 1 && length(module.api.api_environment_variables) > 0
    error_message = "the api list in cmd/api/main.go gave no setting names, so nothing was compared"
  }

  assert {
    condition     = replace(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], ""), "/\"[A-Z][A-Z0-9_]*\"|config\\.DatabaseSource|config\\.AdminTOTPKeySource|\\/\\/[^\\n]*|[,\\s]/", "") == "" && length(module.api.api_environment_variables) > 0
    error_message = "every entry in the api list must be a quoted name, config.DatabaseSource or config.AdminTOTPKeySource (a choice between ADMIN_TOTP_KEY and ADMIN_TOTP_KEY_PARAMETER, which is in the optional list); anything else (another constant) cannot be compared; a // comment is ignored"
  }

  assert {
    condition     = toset(keys(module.api.api_environment_variables)) == toset(concat([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], "")) : m[0]], strcontains(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], ""), "config.DatabaseSource") ? ["DATABASE_URL_PARAMETER"] : [], ["AWS_LWA_PORT", "SETTINGS_REPO", "SETTINGS_REF", "SETTINGS_TOKEN_PARAM", "AWS_BUDGET_NAME", "AWS_ACCOUNT_ID", "AIRANK_FUNCTION_NAME", "INGEST_FUNCTION_NAME", "SITE_SUMMARY_SCHEDULE", "AI_SUBJECT_KEY_SECRET_PARAMETER", "AI_PROVIDER_API_KEY_PARAMETER", "ADMIN_TOTP_KEY_PARAMETER", "API_TIMEOUT_SECONDS", "TRACING_ENABLED", "TRACE_MONTHLY_CAP"]))
    error_message = "the api function must have exactly the settings its Go list names (DATABASE_URL_PARAMETER for config.DatabaseSource) plus AWS_LWA_PORT and the optional keys SETTINGS_REPO, SETTINGS_REF, SETTINGS_TOKEN_PARAM, the budget pair (AWS_BUDGET_NAME, AWS_ACCOUNT_ID), AIRANK_FUNCTION_NAME, INGEST_FUNCTION_NAME, SITE_SUMMARY_SCHEDULE, the AI and admin TOTP parameters, API_TIMEOUT_SECONDS and TRACING_ENABLED: missing ${join(",", setsubtract(toset(concat([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], "")) : m[0]], strcontains(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], ""), "config.DatabaseSource") ? ["DATABASE_URL_PARAMETER"] : [], ["AWS_LWA_PORT", "SETTINGS_REPO", "SETTINGS_REF", "SETTINGS_TOKEN_PARAM", "AWS_BUDGET_NAME", "AWS_ACCOUNT_ID", "AIRANK_FUNCTION_NAME", "INGEST_FUNCTION_NAME", "SITE_SUMMARY_SCHEDULE", "AI_SUBJECT_KEY_SECRET_PARAMETER", "AI_PROVIDER_API_KEY_PARAMETER", "ADMIN_TOTP_KEY_PARAMETER", "API_TIMEOUT_SECONDS", "TRACING_ENABLED", "TRACE_MONTHLY_CAP"])), keys(module.api.api_environment_variables)))}, extra ${join(",", setsubtract(keys(module.api.api_environment_variables), toset(concat([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], "")) : m[0]], strcontains(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], ""), "config.DatabaseSource") ? ["DATABASE_URL_PARAMETER"] : [], ["AWS_LWA_PORT", "SETTINGS_REPO", "SETTINGS_REF", "SETTINGS_TOKEN_PARAM", "AWS_BUDGET_NAME", "AWS_ACCOUNT_ID"]))))}"
  }

  assert {
    condition     = alltrue([for k in toset(concat([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], "")) : m[0]], strcontains(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], ""), "config.DatabaseSource") ? ["DATABASE_URL_PARAMETER"] : [], ["AWS_LWA_PORT", "SETTINGS_REPO", "SETTINGS_REF", "SETTINGS_TOKEN_PARAM", "AWS_BUDGET_NAME", "AWS_ACCOUNT_ID", "AIRANK_FUNCTION_NAME", "INGEST_FUNCTION_NAME", "SITE_SUMMARY_SCHEDULE", "AI_SUBJECT_KEY_SECRET_PARAMETER", "AI_PROVIDER_API_KEY_PARAMETER", "ADMIN_TOTP_KEY_PARAMETER", "API_TIMEOUT_SECONDS", "TRACING_ENABLED", "TRACE_MONTHLY_CAP"])) : k == "AI_PROVIDER_API_KEY_PARAMETER" || trimspace(lookup(module.api.api_environment_variables, k, "")) != ""])
    error_message = "every required api setting must have a non-blank value; blank or missing: ${join(",", [for k in toset(concat([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], "")) : m[0]], strcontains(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/api/main.go"))[0][0], ""), "config.DatabaseSource") ? ["DATABASE_URL_PARAMETER"] : [], ["AWS_LWA_PORT", "SETTINGS_REPO", "SETTINGS_REF", "SETTINGS_TOKEN_PARAM", "AWS_BUDGET_NAME", "AWS_ACCOUNT_ID", "AIRANK_FUNCTION_NAME", "INGEST_FUNCTION_NAME", "SITE_SUMMARY_SCHEDULE", "AI_SUBJECT_KEY_SECRET_PARAMETER", "AI_PROVIDER_API_KEY_PARAMETER", "ADMIN_TOTP_KEY_PARAMETER", "API_TIMEOUT_SECONDS", "TRACING_ENABLED", "TRACE_MONTHLY_CAP"])) : k if trimspace(lookup(module.api.api_environment_variables, k, "")) == ""])}"
  }

  assert {
    condition     = !contains(keys(module.api.api_environment_variables), "DATABASE_URL")
    error_message = "no function may be given DATABASE_URL: the database address must never be in a Lambda setting"
  }

  assert {
    condition     = !anytrue([for v in values(module.api.api_environment_variables) : can(regex("(?i)postgres(ql)?:", v))])
    error_message = "no api setting value may look like a connection string"
  }

  # --- mcp: the names come from cmd/mcp/main.go ---
  assert {
    condition     = length(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))) == 1 && length(module.api.mcp_environment_variables) > 0
    error_message = "cmd/mcp/main.go must contain exactly one `var requiredSettings = []string{...}` list"
  }

  # The capture above stops at the first `}`; one inside a // comment would end the list early and silently drop
  # the names after it, so a `}` followed by an indented line (more of the list) is refused.
  assert {
    condition     = length(regexall("var requiredSettings = \\[\\]string\\{[^}]*\\}\\n\\t", file("../../../cmd/mcp/main.go"))) == 0 && length(module.api.mcp_environment_variables) > 0
    error_message = "cmd/mcp/main.go: a `}` inside the requiredSettings list (probably in a // comment) ends the list early; remove it"
  }

  assert {
    condition     = length([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], "")) : m[0]]) >= 1 && length(module.api.mcp_environment_variables) > 0
    error_message = "the mcp list in cmd/mcp/main.go gave no setting names, so nothing was compared"
  }

  assert {
    condition     = replace(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], ""), "/\"[A-Z][A-Z0-9_]*\"|config\\.DatabaseSource|config\\.AdminTOTPKeySource|\\/\\/[^\\n]*|[,\\s]/", "") == "" && length(module.api.mcp_environment_variables) > 0
    error_message = "every entry in the mcp list must be a quoted name or exactly config.DatabaseSource; anything else (another constant) cannot be compared; a // comment is ignored"
  }

  assert {
    condition     = toset(keys(module.api.mcp_environment_variables)) == toset(concat([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], "")) : m[0]], strcontains(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], ""), "config.DatabaseSource") ? ["DATABASE_URL_PARAMETER"] : [], ["AWS_LWA_PORT", "TRACING_ENABLED", "TRACE_MONTHLY_CAP"]))
    error_message = "the mcp function must have exactly the settings its Go list names (DATABASE_URL_PARAMETER for config.DatabaseSource) plus AWS_LWA_PORT and TRACING_ENABLED (v1-34, not required by Go): missing ${join(",", setsubtract(toset(concat([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], "")) : m[0]], strcontains(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], ""), "config.DatabaseSource") ? ["DATABASE_URL_PARAMETER"] : [], ["AWS_LWA_PORT", "TRACING_ENABLED", "TRACE_MONTHLY_CAP"])), keys(module.api.mcp_environment_variables)))}, extra ${join(",", setsubtract(keys(module.api.mcp_environment_variables), toset(concat([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], "")) : m[0]], strcontains(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], ""), "config.DatabaseSource") ? ["DATABASE_URL_PARAMETER"] : [], ["AWS_LWA_PORT", "TRACING_ENABLED"]))))}"
  }

  assert {
    condition     = alltrue([for k in toset(concat([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], "")) : m[0]], strcontains(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], ""), "config.DatabaseSource") ? ["DATABASE_URL_PARAMETER"] : [], ["AWS_LWA_PORT"])) : trimspace(lookup(module.api.mcp_environment_variables, k, "")) != ""])
    error_message = "every required mcp setting must have a non-blank value; blank or missing: ${join(",", [for k in toset(concat([for m in regexall("\"([A-Z][A-Z0-9_]*)\"", try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], "")) : m[0]], strcontains(try(regexall("var requiredSettings = \\[\\]string\\{([^}]*)\\}", file("../../../cmd/mcp/main.go"))[0][0], ""), "config.DatabaseSource") ? ["DATABASE_URL_PARAMETER"] : [], ["AWS_LWA_PORT"])) : k if trimspace(lookup(module.api.mcp_environment_variables, k, "")) == ""])}"
  }

  assert {
    condition     = !contains(keys(module.api.mcp_environment_variables), "DATABASE_URL")
    error_message = "no function may be given DATABASE_URL: the database address must never be in a Lambda setting"
  }

  assert {
    condition     = !anytrue([for v in values(module.api.mcp_environment_variables) : can(regex("(?i)postgres(ql)?:", v))])
    error_message = "no mcp setting value may look like a connection string"
  }

  assert {
    condition     = lookup(module.api.api_environment_variables, "LOG_LEVEL", "") == "info"
    error_message = "the api function must have LOG_LEVEL=info"
  }

  assert {
    condition     = lookup(module.api.api_environment_variables, "DATABASE_URL_PARAMETER", "") == "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"
    error_message = "DATABASE_URL_PARAMETER must be exactly the pooled address parameter /techlatam/dev/database_url: not the direct one, not another environment"
  }

  assert {
    condition     = lookup(module.api.api_environment_variables, "AUTH_MODE", "") == "aws"
    error_message = "the api function must have AUTH_MODE exactly aws: dev login must never reach Lambda"
  }

  assert {
    condition     = lookup(module.api.api_environment_variables, "COGNITO_USER_POOL_ID", "") == "us-east-2_ExamplePooldev" && module.auth.user_pool_id == "us-east-2_ExamplePooldev"
    error_message = "COGNITO_USER_POOL_ID must be this environment's auth module user_pool_id output"
  }

  assert {
    condition     = lookup(module.api.api_environment_variables, "COGNITO_APP_CLIENT_ID", "") == "example-client-id-dev" && module.auth.app_client_id == "example-client-id-dev"
    error_message = "COGNITO_APP_CLIENT_ID must be this environment's auth module app_client_id output"
  }

  assert {
    condition     = lookup(module.api.api_environment_variables, "ID_TOKEN_TTL_MINUTES", "") == tostring(module.auth.id_token_validity_minutes)
    error_message = "ID_TOKEN_TTL_MINUTES must equal the pool client's id_token_validity (the deletion tombstone must outlive the ID token)"
  }

  assert {
    condition     = lookup(module.api.api_environment_variables, "API_PORT", "") == lookup(module.api.api_environment_variables, "AWS_LWA_PORT", "x")
    error_message = "the api function's API_PORT must equal AWS_LWA_PORT"
  }

  assert {
    condition     = lookup(module.api.mcp_environment_variables, "AUTH_MODE", "") == "aws"
    error_message = "the mcp function must have AUTH_MODE exactly aws"
  }

  assert {
    condition = (
      lookup(module.api.api_environment_variables, "SITE_URL", "") == "https://dev.example.test" &&
      lookup(module.api.api_environment_variables, "API_URL", "") == "https://api.dev.example.test" &&
      lookup(module.api.api_environment_variables, "MCP_URL", "") == "https://mcp.dev.example.test/mcp" &&
      lookup(module.api.mcp_environment_variables, "API_URL", "") == "https://api.dev.example.test"
    )
    error_message = "SITE_URL, API_URL and MCP_URL (api function) and API_URL (mcp function) must be this environment's website origin, API domain and MCP address, with no trailing slash"
  }

  assert {
    condition     = lookup(module.api.mcp_environment_variables, "MCP_URL", "") == "https://mcp.dev.example.test/mcp"
    error_message = "MCP_URL must be exactly https://mcp.dev.example.test/mcp, this environment's MCP custom domain"
  }

  assert {
    condition     = lookup(module.api.mcp_environment_variables, "MCP_PORT", "") == lookup(module.api.mcp_environment_variables, "AWS_LWA_PORT", "x")
    error_message = "the mcp function's MCP_PORT must equal AWS_LWA_PORT"
  }

  # --- the two roles' policies: each whole statement list, compared as text ---
  # Effect, Action and Resource of every statement are in the literal, so
  # widening an action, flipping an effect or adding a statement fails here.
  assert {
    condition = jsonencode(jsondecode(module.api.api_policy).Statement) == jsonencode([
      {
        Sid      = "WriteOwnLogGroup"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-api:*"
      },
      {
        Sid      = "ReadSettingsToken"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter"]
        Resource = "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/settings/github_token"
      },
      {
        Sid      = "DeleteOwnCognitoUser"
        Effect   = "Allow"
        Action   = ["cognito-idp:AdminUserGlobalSignOut", "cognito-idp:AdminDeleteUser"]
        Resource = "arn:aws:cognito-idp:us-east-2:000000000000:userpool/us-east-2_ExamplePooldev"
      },
      {
        Sid      = "ReadOwnBudget"
        Effect   = "Allow"
        Action   = ["budgets:ViewBudget"]
        Resource = "arn:aws:budgets::000000000000:budget/tl-dev-budget-10-example"
      },
      {
        Sid    = "ReadOwnParameters"
        Effect = "Allow"
        Action = ["ssm:GetParameter", "ssm:GetParameters"]
        Resource = [
          "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url",
          "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/ai_subject_key_secret",
          "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/openrouter_api_key",
          "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/admin_totp_key",
        ]
      },
    ])
    error_message = "the api role must hold exactly: its own log group, the one settings token parameter, the Cognito delete grant on the one pool, the read of the one budget, and read of the pooled address parameter, the AI subject key, the model provider key (v0-42) and the admin second-factor key, nothing else; got ${jsonencode(jsondecode(module.api.api_policy).Statement)}"
  }

  assert {
    condition = jsonencode(jsondecode(module.api.mcp_policy).Statement) == jsonencode([
      {
        Sid      = "WriteOwnLogGroup"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "arn:aws:logs:us-east-2:000000000000:log-group:/aws/lambda/tl-dev-mcp:*"
      },
      {
        Sid      = "ReadOwnParameters"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter", "ssm:GetParameters"]
        Resource = ["arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/database_url"]
      },
    ])
    error_message = "the mcp role must hold exactly: its own log group, and read of the one pooled address parameter /techlatam/dev/database_url (no wildcard, no KMS); got ${jsonencode(jsondecode(module.api.mcp_policy).Statement)}"
  }

  assert {
    condition     = flatten([for st in jsondecode(module.api.api_policy).Statement : st.Resource if st.Sid == "ReadOwnParameters"]) == [lookup(module.api.api_environment_variables, "DATABASE_URL_PARAMETER", ""), lookup(module.api.api_environment_variables, "AI_SUBJECT_KEY_SECRET_PARAMETER", ""), lookup(module.api.api_environment_variables, "AI_PROVIDER_API_KEY_PARAMETER", ""), lookup(module.api.api_environment_variables, "ADMIN_TOTP_KEY_PARAMETER", "")]
    error_message = "the api role's ssm:GetParameter resources must be exactly the ARNs named by the *_PARAMETER settings"
  }

  assert {
    condition     = flatten([for st in jsondecode(module.api.mcp_policy).Statement : st.Resource if st.Sid == "ReadOwnParameters"]) == [lookup(module.api.mcp_environment_variables, "DATABASE_URL_PARAMETER", "")]
    error_message = "the mcp role's ssm:GetParameter resource must be the one ARN in DATABASE_URL_PARAMETER, nothing wider"
  }
}

# The AI secrets (v0-42, spec C-007): names only in the environment, never a value. Dev's API and its airank function
# may read the provider key; the airank role reads exactly what the API reads.
run "ai_secrets" {
  command = plan

  assert {
    condition     = endswith(module.api.api_environment_variables["AI_PROVIDER_API_KEY_PARAMETER"], "/techlatam/dev/openrouter_api_key") && endswith(module.api.api_environment_variables["AI_SUBJECT_KEY_SECRET_PARAMETER"], "/techlatam/dev/ai_subject_key_secret")
    error_message = "dev's API must name the provider key and the subject key parameters"
  }
  assert {
    condition     = module.api.airank_environment_variables["AI_PROVIDER_API_KEY_PARAMETER"] == module.api.api_environment_variables["AI_PROVIDER_API_KEY_PARAMETER"] && module.api.airank_environment_variables["TECHLATAM_MODE"] == "airank"
    error_message = "dev's airank function must see the same AI parameters as the API, in ranking mode"
  }
  assert {
    condition     = flatten([for st in jsondecode(module.api.airank_policy).Statement : st.Resource if st.Sid == "ReadOwnParameters"]) == flatten([for st in jsondecode(module.api.api_policy).Statement : st.Resource if st.Sid == "ReadOwnParameters"])
    error_message = "the airank role must read exactly the parameters the API reads"
  }
}

# The settings refresh (v0-09): this environment's API gets the repo, ref and the
# name of the token parameter, and its role reads exactly that parameter's ARN.
# The ingest function is given none of it (it takes only its own variables).
run "settings_refresh" {
  command = plan

  assert {
    condition = (
      module.api.api_environment_variables["SETTINGS_REPO"] == var.settings_repo
      && module.api.api_environment_variables["SETTINGS_REF"] == var.settings_ref
      && module.api.api_environment_variables["SETTINGS_TOKEN_PARAM"] == "/techlatam/dev/settings/github_token"
    )
    error_message = "the api function must get SETTINGS_REPO, SETTINGS_REF and the dev token parameter's name"
  }
  assert {
    condition     = !contains(keys(module.api.api_environment_variables), "SETTINGS_TOKEN")
    error_message = "the token itself must never be a function setting"
  }
  assert {
    condition     = length([for st in jsondecode(module.api.api_policy).Statement : st if st.Sid == "ReadSettingsToken" && st.Resource == "arn:aws:ssm:us-east-2:000000000000:parameter/techlatam/dev/settings/github_token"]) == 1
    error_message = "the api role must read the settings token through one statement on that one parameter's ARN"
  }
  assert {
    condition     = length([for k in keys(module.api.mcp_environment_variables) : k if startswith(k, "SETTINGS_")]) == 0
    error_message = "the mcp function must get no SETTINGS_* setting"
  }
}

# Ingest on AWS: it reads the database address from the same pooled parameter the API reads, and a failed run
# notifies the cost module's alerts topic.
run "ingest_runs_on_aws" {
  command = plan

  assert {
    condition     = module.ingest.environment_variables["DATABASE_URL_PARAMETER"] == module.data.database_url_parameter_arn
    error_message = "ingest must read the pooled database address parameter"
  }
  assert {
    condition     = module.ingest.environment_variables["LOG_LEVEL"] == "info" && !contains(keys(module.ingest.environment_variables), "DATABASE_URL")
    error_message = "ingest gets LOG_LEVEL and the parameter name, never a connection string"
  }
  assert {
    condition     = module.ingest.errors_alarm_name == "${local.name_prefix}-ingest-errors"
    error_message = "ingest must have its Errors alarm"
  }
  assert {
    condition     = var.ingest_reserved_concurrent_executions == 1
    error_message = "dev ingest must reserve one execution so its schedule runs"
  }
}

# Dev gate (v0-39): the website carries a Basic-auth gate and noindex, the
# function holds only the credential's hash, and the ingest schedule runs by
# default.
run "dev_gate_on_and_ingest_schedule_enabled" {
  command = plan

  assert {
    condition     = module.ingest.schedule_state == "ENABLED"
    error_message = "dev's ingest schedule must run by default (ingest_schedule_enabled defaults to true)"
  }
  assert {
    condition     = module.site.trailing_slash_function_code != file("${path.module}/../../modules/site/functions/trailing-slash.js")
    error_message = "dev's site function must carry the gate, not the bare trailing-slash code"
  }
  assert {
    condition     = module.site.custom_response_headers == ["X-Robots-Tag: noindex, nofollow"]
    error_message = "dev's website must answer with X-Robots-Tag: noindex, nofollow"
  }
  assert {
    condition     = !strcontains(module.site.trailing_slash_function_code, "example-fake-password-for-tests")
    error_message = "the password must never be in the function code"
  }
}

# The manual lever: false in the private tfvars pauses dev's schedule.
run "dev_ingest_schedule_paused" {
  command = plan

  variables {
    ingest_schedule_enabled = false
  }

  assert {
    condition     = module.ingest.schedule_state == "DISABLED"
    error_message = "ingest_schedule_enabled = false must set dev's ingest schedule to DISABLED"
  }
}

# Tracing and SLO switches (v1-34): every one is off by default and reaches the modules.
run "observability_off_by_default" {
  command = plan

  assert {
    condition     = length(module.slo.alarm_names) == 0 && length(module.slo.metric_filter_names) == 0
    error_message = "no SLO alarm or metric filter may exist with the defaults"
  }
  assert {
    condition = (
      module.api.api_environment_variables["TRACING_ENABLED"] == "false" &&
      module.api.mcp_environment_variables["TRACING_ENABLED"] == "false" &&
      module.ingest.environment_variables["TRACING_ENABLED"] == "false"
    )
    error_message = "tracing must be off on api, mcp and ingest with the defaults"
  }
  assert {
    condition     = !strcontains(module.api.api_policy, "xray:") && !strcontains(module.api.mcp_policy, "xray:")
    error_message = "no X-Ray permission may exist with the defaults"
  }
}

run "observability_switches_reach_the_modules" {
  command = plan

  variables {
    tracing_enabled = true
  }

  assert {
    condition = (
      module.api.api_environment_variables["TRACING_ENABLED"] == "true" &&
      module.api.mcp_environment_variables["TRACING_ENABLED"] == "true" &&
      module.ingest.environment_variables["TRACING_ENABLED"] == "true"
    )
    error_message = "tracing_enabled must reach api, mcp and ingest"
  }
  assert {
    condition = (
      module.api.api_environment_variables["TRACE_MONTHLY_CAP"] == "40000" &&
      module.api.mcp_environment_variables["TRACE_MONTHLY_CAP"] == "40000" &&
      module.ingest.environment_variables["TRACE_MONTHLY_CAP"] == "40000"
    )
    error_message = "trace_monthly_cap (default 40000) must reach api, mcp and ingest"
  }
  assert {
    condition     = length(module.slo.alarm_names) == 0 && length(module.slo.metric_filter_names) == 0
    error_message = "dev with tracing on must plan no SLO alarm and no metric filter"
  }
}

# v1-65: dev never has SLO alarms, whatever is set.
run "dev_refuses_slo_alarms" {
  command = plan

  variables {
    slo_alarms_enabled = true
  }

  expect_failures = [var.slo_alarms_enabled]
}

# v1-65: the trace cap is at most 40,000 a month per environment.
run "trace_cap_above_40000_is_refused" {
  command = plan

  variables {
    tracing_enabled   = true
    trace_monthly_cap = 40001
  }

  expect_failures = [var.trace_monthly_cap]
}

# v1-55: the daily spend snapshot reads the one budget, like the API (AGENTS.md outbound exception 4): the sitestats
# role gets one view-only statement on that budget's ARN, and nothing else widens.
run "sitestats_reads_the_one_budget" {
  command = plan

  assert {
    condition = jsonencode(module.sitelogs.sitestats_budget_statements) == jsonencode([
      {
        Sid      = "ReadOwnBudget"
        Effect   = "Allow"
        Action   = ["budgets:ViewBudget"]
        Resource = "arn:aws:budgets::000000000000:budget/tl-dev-budget-10-example"
      }
    ])
    error_message = "the sitestats role's policy must have exactly one ReadOwnBudget statement: budgets:ViewBudget on the one budget's ARN"
  }
}

# v1-77: dev adopts the root branch of a Neon project of its own; "production"
# is prod's branch name and is refused here.
run "dev_root_refuses_production_branch" {
  command = plan

  variables {
    neon_branch_name = "production"
  }

  expect_failures = [var.neon_branch_name]
}

run "dev_root_accepts_main_branch" {
  command = plan

  variables {
    neon_branch_name = "main"
  }

  assert {
    condition     = module.data.neon_branch_id == "example-branch-00000000"
    error_message = "dev must plan with its own project's root branch named main"
  }
}
