# ingestrun.tf — the admin Sources tab's one-source re-run (v1-21, AGENTS.md outbound exception 7).
#
# The API starts a re-run with an async Lambda invoke of the ingest function, carrying only the source name. The api
# role may do exactly that, on that one function: one action, one ARN, never a wildcard. A separate policy keeps the
# api role's main policy (iam.tf) unchanged, as for airank.

resource "aws_iam_role_policy" "api_invoke_ingest" {
  name = "${var.name_prefix}-api-invoke-ingest"
  role = aws_iam_role.api.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Sid      = "InvokeIngest"
      Effect   = "Allow"
      Action   = ["lambda:InvokeFunction"]
      Resource = var.ingest_function_arn
    }]
  })
}
