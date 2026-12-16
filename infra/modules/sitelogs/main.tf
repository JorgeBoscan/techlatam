# main.tf — the private site-log bucket (v1-24, gate 1). CloudFront's standard
# logging v2 (delivery.tf) writes gzip W3C access logs here; the sitestats
# function (function.tf) reads one UTC day of them, counts, and writes only
# totals to the database. The files hold visitor IP addresses, so the bucket is
# private, encrypted, and every object expires after var.log_expiry_days.
#
# Pins match infra/envs/*/versions.tf exactly; declared via required_providers
# only (the environment root configures providers). The bucket and the function
# are regional (default provider); the delivery is a CloudWatch Logs resource of
# the CloudFront (us-east-1) side, on the aws.us_east_1 alias, like the site
# module's CloudFront resources.
terraform {
  required_version = "~> 1.17.2"

  required_providers {
    aws = {
      source                = "hashicorp/aws"
      version               = "6.74.0" # exact pin; bump only via Dependabot
      configuration_aliases = [aws.us_east_1]
    }

    archive = {
      source  = "hashicorp/archive"
      version = "2.8.1" # exact pin; bump only via Dependabot
    }
  }
}

data "aws_caller_identity" "current" {}

resource "aws_s3_bucket" "logs" {
  # checkov:skip=CKV_AWS_18:no access-logging bucket for the log bucket: it holds only short-lived raw logs, a second bucket would only log access to those logs, and the cost is not approved (gate 1). Review by 2027-05-30.
  # checkov:skip=CKV_AWS_21:versioning off on purpose: these are throw-away logs deleted after var.log_expiry_days (privacy policy §7); versions would keep a deleted visitor address longer than the policy says. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_145:AWS-managed SSE-S3 (below) is the approved encryption; a customer-managed KMS key is a paid resource not approved (gate 1), and the log delivery service would need key-policy access. Review by 2027-05-30.
  # checkov:skip=CKV2_AWS_62:no event notification: the summary is pulled by a daily schedule, not pushed per object. Review by 2027-05-30.
  # checkov:skip=CKV_AWS_144:no cross-region replication: raw logs are throw-away and expire in days; a replica would double the copies of the visitor addresses. Review by 2027-05-30.
  bucket_prefix = "${var.name_prefix}-site-logs-"
  tags          = var.tags
}

resource "aws_s3_bucket_public_access_block" "logs" {
  bucket = aws_s3_bucket.logs.id

  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

# No ACLs at all: every object is owned by this bucket. The delivery writes with
# the bucket policy below, not an ACL grant.
resource "aws_s3_bucket_ownership_controls" "logs" {
  bucket = aws_s3_bucket.logs.id

  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "logs" {
  bucket = aws_s3_bucket.logs.id

  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

# Every object expires after var.log_expiry_days: the retention the privacy
# policy promises. The sitestats function gets the same number as
# SITE_LOGS_EXPIRY_DAYS (function.tf) and the module test fails if they differ.
resource "aws_s3_bucket_lifecycle_configuration" "logs" {
  bucket = aws_s3_bucket.logs.id

  rule {
    id     = "expire-raw-logs"
    status = "Enabled"

    filter {}

    expiration {
      days = var.log_expiry_days
    }

    abort_incomplete_multipart_upload {
      days_after_initiation = 1
    }
  }
}

# Only the log delivery service may write, only under the log prefix, only for
# this account and only from this environment's one delivery source. Nothing is
# readable through the bucket policy: the sitestats role's own IAM policy reads.
resource "aws_s3_bucket_policy" "logs" {
  bucket = aws_s3_bucket.logs.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Sid       = "AllowLogDeliveryWrite"
      Effect    = "Allow"
      Principal = { Service = "delivery.logs.amazonaws.com" }
      Action    = "s3:PutObject"
      Resource  = "${aws_s3_bucket.logs.arn}/${var.log_prefix}*"
      Condition = {
        StringEquals = { "aws:SourceAccount" = data.aws_caller_identity.current.account_id }
        ArnEquals    = { "aws:SourceArn" = local.delivery_source_arn }
      }
    }]
  })

  depends_on = [aws_s3_bucket_public_access_block.logs]
}
