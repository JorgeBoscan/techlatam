# iam.tf — the policy attached to the deploy role (T035, FR-016): exactly
# what a code deploy needs, each statement scoped to an ARN from an
# input, never `"*"`. main.tf is WHO may assume the role; this file is
# WHAT the role may do once assumed — the two concerns this module's
# NFR-008 split keeps apart.
#
# Built with plain `jsonencode`, not `data "aws_iam_policy_document"` —
# same reasoning as main.tf's assume_role_policy and
# infra/modules/api/iam.tf's comment: under `mock_provider "aws" {}`
# that data source's `.json` output is a mock placeholder, not the real
# rendered policy.
locals {
  site_bucket_objects_arn = "${var.site_bucket_arn}/*"
}

resource "aws_iam_role_policy" "deploy" {
  name = "${var.name_prefix}-deploy-policy"
  role = aws_iam_role.deploy.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = concat(
      [
        {
          # Ship code, not infrastructure (FR-016) — deliberately NO
          # lambda:UpdateFunctionConfiguration. Memory, timeout,
          # environment variables and every other configuration
          # attribute are infra/modules/api's and infra/modules/ingest's
          # to set; granting this role the power to change them would
          # let a routine code deploy silently diverge the running
          # function from the Terraform definition that WP03 made
          # drift-visible — the same "no drift" guarantee FR-016 exists
          # to protect would then depend on nobody ever using a
          # permission this role has but should not. GetFunction is
          # granted because WP10's deploy workflow reads the function's
          # current state (e.g. to confirm the new version published)
          # before invalidating the CDN; it discloses no secret.
          Sid    = "ShipFunctionCode"
          Effect = "Allow"
          Action = ["lambda:UpdateFunctionCode", "lambda:PublishVersion", "lambda:GetFunction"]
          Resource = [
            var.api_function_arn,
            var.mcp_function_arn,
            var.ingest_function_arn,
            var.sitestats_function_arn,
            var.airank_function_arn,
          ]
        },
        {
          # Exactly ONE parameter ARN, never a prefix or a wildcard — the
          # DIRECT, UNPOOLED parameter used for the migration step,
          # conventionally named /techlatam/<env>/database_url_direct
          # (research.md R7, corrected: R7 previously said this role's
          # grant "names both parameters"; that wording was an
          # over-grant and has been fixed). Transaction-mode pooling
          # drops session-scoped state between statements, which breaks
          # schema migrations; migrations must run over the direct
          # connection instead. The POOLED connection string is
          # deliberately NOT granted here: the application reads it
          # through its own execution role (infra/modules/api's,
          # infra/modules/ingest's), and this deploy role has no
          # migration-time or any other use for it. A runtime-adjacent
          # role that CAN read the pooled string will eventually be
          # given a reason to use it, and the failure mode that follows
          # — exhausting the pooler's connection limit — does not show up
          # as a Terraform error; it shows up as an intermittent
          # production fault, which is a strictly worse way to find out.
          # This exact parameter name is a three-place coupling: this ARN
          # (from WP09, naming the same parameter), WP10's deploy
          # workflow (which must read a parameter of the same name for
          # its migration step), and WP12's runbook (which tells the
          # maintainer to create a parameter under that same name).
          # Changing the name in only one of the three breaks the
          # migration step at deploy time, not at `terraform plan` time —
          # nothing here can catch that kind of drift mechanically;
          # README.md names the same convention for a reviewer checking
          # the other two places.
          Sid      = "ReadDeployParameters"
          Effect   = "Allow"
          Action   = ["ssm:GetParameter", "ssm:GetParameters"]
          Resource = [var.database_url_direct_parameter_arn]
        },
        {
          Sid      = "UploadSiteObjects"
          Effect   = "Allow"
          Action   = ["s3:PutObject", "s3:DeleteObject"]
          Resource = local.site_bucket_objects_arn
        },
        {
          Sid      = "ListSiteBucket"
          Effect   = "Allow"
          Action   = ["s3:ListBucket"]
          Resource = var.site_bucket_arn
        },
        {
          Sid      = "InvalidateSiteDistribution"
          Effect   = "Allow"
          Action   = ["cloudfront:CreateInvalidation"]
          Resource = var.distribution_arn
        },
      ],
      # Only if the SecureString parameter above uses an explicit,
      # non-AWS-managed KMS key (infra/modules/api/iam.tf's and
      # infra/modules/ingest/iam.tf's identical pattern) — null grants no
      # kms:Decrypt statement at all.
      var.kms_key_arn != null ? [{
        Sid      = "DecryptDeployParameters"
        Effect   = "Allow"
        Action   = ["kms:Decrypt"]
        Resource = var.kms_key_arn
      }] : [],
      # Explicit Deny on the state bucket, belt-and-braces on the one
      # resource whose compromise would undo every other control this
      # mission has (T035 step 4): no statement above grants this role
      # any s3 action on the state bucket, so this Deny changes nothing
      # an Allow statement here grants today — it exists so a future
      # edit that widens an S3 Resource to something broader still
      # cannot reach the state bucket, because IAM always evaluates an
      # explicit Deny before any Allow. Only added when the state
      # bucket's ARN is available as an input; if it is not, README.md
      # says so rather than this module guessing a bucket name.
      var.state_bucket_arn != null ? [{
        Sid      = "DenyStateBucket"
        Effect   = "Deny"
        Action   = "s3:*"
        Resource = [var.state_bucket_arn, "${var.state_bucket_arn}/*"]
      }] : [],
    )
  })

  # No iam:*, no sts:AssumeRole, no apigateway:*, no cognito-idp:*, no
  # route53:* anywhere in this statement list (T035 step 3) — and no
  # AWS-managed policy is attached to aws_iam_role.deploy anywhere in
  # this module (T035 step 5): this aws_iam_role_policy (inline) is the
  # only policy this role carries.
}
