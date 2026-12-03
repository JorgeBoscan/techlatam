# main.tf — the site bucket, with no read path except the distribution's
# origin access control (T024, FR-002). The certificate, response-headers
# policy and distribution live in cloudfront.tf; every Route 53 record
# this module owns (the site alias, the api./mcp. aliases, the auth.
# alias, and every certificate-validation record) lives in dns.tf — four
# files, not one, to stay under NFR-008's 200-line ceiling, the same way
# infra/modules/api and infra/modules/auth already split main.tf across
# files (infra/modules/README.md's Size section sanctions this split).
#
# Pins match infra/envs/*/versions.tf exactly (NFR-006); not this work
# package's to change. Declared via required_providers only — no
# `provider` block — because the environment root configures providers
# and passes them into every module it calls (infra/modules/README.md).
terraform {
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0" # exact pin; bump only via Dependabot

      # The default (regional) provider covers only the bucket in this
      # file. Every resource in cloudfront.tf and dns.tf is edge/global
      # (an ACM certificate behind CloudFront, CloudFront itself, or a
      # Route 53 record) and uses this alias instead —
      # infra/modules/README.md's Region section names all three
      # resource classes explicitly. An AWS-managed SCP
      # (UsEast1Partitional) denies regional services in us-east-1 on
      # this account type (spec C-009), so declaring the bucket on the
      # default provider and everything edge on this alias is not a
      # style choice: getting it backwards fails at the maintainer's
      # apply with a permissions error that looks unrelated to the real
      # cause. The environment root passes this alias in (its own
      # `provider "aws" { alias = "us_east_1" }` block, e.g.
      # infra/envs/prod/main.tf).
      configuration_aliases = [aws.us_east_1]
    }
  }
}

# --- The site bucket (T024 step 1) -----------------------------------------
#
# Regional, on the default provider — unlike every other resource this
# module declares. An S3 bucket is itself a regional resource; there is
# no "edge" variant of it, so the us-east-1 alias above is never used
# here (cloudfront.tf and dns.tf use it instead).
resource "aws_s3_bucket" "site" {
  bucket_prefix = "${var.name_prefix}-site-"
  tags          = var.tags

  # checkov:skip=CKV_AWS_18:no S3 access-logging destination bucket in this mission — see cloudfront.tf's logging decision, which this bucket inherits (no second log destination for the same reason, C-007). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_145:AWS-managed SSE-S3 key (below) is sufficient for a public static export with nothing CV-related or otherwise sensitive in it; no customer-managed key without the maintainer's approval (C-007). Review by 2027-05-30.
  # checkov:skip=CKV2_AWS_62:no event notification target (Lambda/SQS/SNS) in this mission — a static export has nothing for this bucket to notify on, and C-008 excludes adding a queue just to satisfy this check. Review by 2027-05-30.
  # checkov:skip=CKV2_AWS_61:no lifecycle rule — this bucket holds the current static export only; WP10 overwrites it on every deploy, and an expiry/transition rule is not named by any requirement here (C-007: no added complexity the task doesn't need). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_144:no cross-region replication — a second regional bucket is cost and complexity ARCHITECTURE §20.7's ~$2-6 budget has no room for, and the distribution (not the bucket) is this site's availability boundary (C-007). Review by 2027-05-30.
}

# All four public-access settings, explicit and on (T024 step 2). Not
# left to account-level defaults: an explicit block here is reviewable
# from this file alone, where an account-level setting would not be.
resource "aws_s3_bucket_public_access_block" "site" {
  bucket = aws_s3_bucket.site.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# ACLs disabled entirely (T024 step 3): BucketOwnerEnforced means every
# object is owned by this bucket, with no ACL ever consulted. FR-002
# says there is exactly one way to read this bucket (the distribution's
# origin access control below); an ACL grant would be a second one.
resource "aws_s3_bucket_ownership_controls" "site" {
  bucket = aws_s3_bucket.site.id

  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

# Encryption at rest (T024 step 5) — AWS-managed SSE-S3, not a
# customer-managed KMS key: the site bucket holds only the public static
# export (web/AGENTS.md), nothing CV-related or otherwise sensitive, so a
# customer-managed key would be cost with no corresponding protection
# gained (C-007: no paid resource without the maintainer's approval).
# See aws_s3_bucket.site's own checkov:skip=CKV_AWS_145 comment above —
# checkov attributes that particular check to the bucket resource
# itself, not to this configuration resource.
resource "aws_s3_bucket_server_side_encryption_configuration" "site" {
  bucket = aws_s3_bucket.site.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

# Versioning (T024 step 5) — so a bad deploy (WP10 uploading a broken
# build) is recoverable by rolling the bucket back, not by rebuilding and
# re-uploading from scratch.
resource "aws_s3_bucket_versioning" "site" {
  bucket = aws_s3_bucket.site.id

  versioning_configuration {
    status = "Enabled"
  }
}

# No aws_s3_bucket_website_configuration resource, anywhere in this
# module (T024 step 6). A website-hosting endpoint is a second, public,
# unauthenticated way to read every object in this bucket — exactly the
# bypass FR-002 and ARCHITECTURE §16 ("S3 bucket readable only by
# CloudFront") forbid. The distribution in cloudfront.tf serves the
# files; this bucket has no public endpoint of its own at all. No
# checkov:skip is suppressing a finding here — there is no resource for
# checkov to flag, because none was declared.

# --- Origin access control (T024 step 4) ------------------------------------
#
# CloudFront/edge: the aws.us_east_1 alias, like every resource in
# cloudfront.tf.
resource "aws_cloudfront_origin_access_control" "site" {
  provider = aws.us_east_1

  name                              = "${var.name_prefix}-site-oac"
  origin_access_control_origin_type = "s3"
  signing_behavior                  = "always"
  signing_protocol                  = "sigv4"
}

# The bucket policy: exactly one statement, granting s3:GetObject to the
# CloudFront service principal only, conditioned on this environment's
# own distribution ARN (T024 step 4). No "*" principal anywhere. Built
# with plain jsonencode, not aws_iam_policy_document — the same choice
# infra/modules/api/README.md records: under mock_provider "aws" {},
# every data source the AWS provider implements is itself mocked, so an
# aws_iam_policy_document data source's .json output would be a mock
# placeholder rather than the real rendered policy; jsonencode is a core
# Terraform function and is unaffected by provider mocking.
resource "aws_s3_bucket_policy" "site" {
  bucket = aws_s3_bucket.site.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid       = "AllowCloudFrontServicePrincipalReadOnly"
        Effect    = "Allow"
        Principal = { Service = "cloudfront.amazonaws.com" }
        Action    = "s3:GetObject"
        Resource  = "${aws_s3_bucket.site.arn}/*"
        Condition = {
          StringEquals = {
            "AWS:SourceArn" = aws_cloudfront_distribution.site.arn
          }
        }
      }
    ]
  })
}
