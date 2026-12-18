# outputs.tf — values WP06 (the site module's gateway origin), WP08 (the
# deploy role) and WP09 (environment wiring) read from this module.
#
# Never a secret, a host, a connection string or an insecure_value (C-006,
# and the sharper edge WP02's review found: nonsensitive(...),
# insecure_value and an endpoint's .host attribute all pass Terraform's
# sensitivity guard silently). Nothing below reads any of those — every
# output is an id, an ARN or a name, none of which carry a credential.

output "api_id" {
  description = "Identifier of the HTTP API."
  value       = aws_apigatewayv2_api.this.id
}

output "api_endpoint" {
  description = <<-EOT
    The HTTP API's default execute-api hostname. Reachable only while
    var.disable_default_endpoint is false (the default); once the two
    regional custom domains below are applied and verified and the
    maintainer flips that input to true on day 6 (ARCHITECTURE §16), this
    hostname stops responding to anything. Not a CloudFront origin: this
    API has no CloudFront distribution in front of it at all (research R5,
    superseded) — an authenticated JSON API gains nothing from edge
    caching. Useful only to confirm the gateway responds before the custom
    domains exist.
  EOT
  value       = aws_apigatewayv2_api.this.api_endpoint
}

# --- Regional custom domains (research R5, superseded) --------------------
# Consumer: WP06's site/DNS module creates the Route 53 alias A/AAAA
# records in the shared zone, aliasing api.<domain> and mcp.<domain> to
# these targets — this is no longer a CloudFront origin, so there is no
# CloudFront distribution domain/zone id output here at all.

output "api_domain_target_domain_name" {
  description = "Regional target domain name for api.<domain>'s Route 53 alias record. Consumer: WP06's site/DNS module."
  value       = aws_apigatewayv2_domain_name.api.domain_name_configuration[0].target_domain_name
}

output "api_domain_hosted_zone_id" {
  description = "Hosted zone id for api.<domain>'s Route 53 alias record (the regional API Gateway target's own zone, not the shared zone WP06 creates the record in). Consumer: WP06's site/DNS module."
  value       = aws_apigatewayv2_domain_name.api.domain_name_configuration[0].hosted_zone_id
}

output "mcp_domain_target_domain_name" {
  description = "Regional target domain name for mcp.<domain>'s Route 53 alias record. Consumer: WP06's site/DNS module."
  value       = aws_apigatewayv2_domain_name.mcp.domain_name_configuration[0].target_domain_name
}

output "mcp_domain_hosted_zone_id" {
  description = "Hosted zone id for mcp.<domain>'s Route 53 alias record (the regional API Gateway target's own zone). Consumer: WP06's site/DNS module."
  value       = aws_apigatewayv2_domain_name.mcp.domain_name_configuration[0].hosted_zone_id
}

output "certificate_arn" {
  description = "ARN of the regional ACM certificate (us-east-2) covering api.<domain> and mcp.<domain>. Not a secret (C-006) — an ACM certificate ARN names no credential."
  value       = aws_acm_certificate.gateway.arn
}

output "certificate_validation_records" {
  description = <<-EOT
    DNS validation records this certificate needs, one per covered domain,
    keyed by domain name so WP06 can use this output directly as a
    for_each value without re-keying it itself (a plain list of objects
    cannot be used as for_each). Consumer: WP06's site/DNS module, which
    already owns the shared zone and record creation — this module takes
    no zone id and creates no record itself, so WP06 must create exactly
    these records and nothing more (no duplication). Not a secret
    (C-006): these are public DNS records, meant to be published.
  EOT
  value = {
    for dvo in aws_acm_certificate.gateway.domain_validation_options : dvo.domain_name => {
      domain_name = dvo.domain_name
      name        = dvo.resource_record_name
      type        = dvo.resource_record_type
      record      = dvo.resource_record_value
    }
  }
}

output "api_function_name" {
  description = "Name of the api Lambda function. WP08's deploy role and WP10's deploy workflow both need it to call update-function-code."
  value       = aws_lambda_function.api.function_name
}

output "api_function_arn" {
  description = "ARN of the api Lambda function."
  value       = aws_lambda_function.api.arn
}

output "mcp_function_name" {
  description = "Name of the mcp Lambda function. WP08's deploy role and WP10's deploy workflow both need it to call update-function-code."
  value       = aws_lambda_function.mcp.function_name
}

output "mcp_function_arn" {
  description = "ARN of the mcp Lambda function."
  value       = aws_lambda_function.mcp.arn
}

output "airank_function_name" {
  description = "Name of the airank Lambda function (the ranking mode of the api binary). The deploy workflow needs it to call update-function-code, like the api function."
  value       = aws_lambda_function.airank.function_name
}

output "airank_function_arn" {
  description = "ARN of the airank Lambda function, the one resource the api role may invoke."
  value       = aws_lambda_function.airank.arn
}

# --- Final settings and policies, for the environment roots' tests -----------
# A root test sees only module outputs, not the resources inside a module.
# None carries a secret: a function's settings never hold a connection string
# (C-006) and a policy names parameters by ARN only.

output "api_environment_variables" {
  description = "The api function's final settings, after the module's own keys are merged over the caller's. Read by the environment roots' tests; contains no secret."
  value       = aws_lambda_function.api.environment[0].variables
}

output "mcp_environment_variables" {
  description = "The mcp function's final settings, after the module's own keys are merged over the caller's. Read by the environment roots' tests; contains no secret."
  value       = aws_lambda_function.mcp.environment[0].variables
}

output "api_policy" {
  description = "The api role's policy as JSON text. Read by the environment roots' tests; contains ARNs only."
  value       = aws_iam_role_policy.api.policy
}

output "mcp_policy" {
  description = "The mcp role's policy as JSON text. Read by the environment roots' tests; contains ARNs only."
  value       = aws_iam_role_policy.mcp.policy
}

output "airank_environment_variables" {
  description = "The airank function's final settings. Read by tests; contains no secret."
  value       = aws_lambda_function.airank.environment[0].variables
}

output "airank_policy" {
  description = "The airank role's policy as JSON text. Read by tests; contains ARNs only."
  value       = aws_iam_role_policy.airank.policy
}

output "api_invoke_airank_policy" {
  description = "The api role's invoke-airank policy as JSON text. Read by tests; contains one ARN."
  value       = aws_iam_role_policy.api_invoke_airank.policy
}

output "mcp_log_group_name" {
  description = "Name of the mcp function's log group, where the SLO metric filter reads the tool-call line."
  value       = aws_cloudwatch_log_group.mcp.name
}
