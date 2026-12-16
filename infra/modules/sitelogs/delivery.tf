# delivery.tf — CloudFront standard logging v2 to the log bucket (v1-24 research
# R1). CloudFront is global, so the delivery source, destination and delivery
# live in us-east-1 (aws.us_east_1); the bucket is regional (main.tf).
#
# The fields are an explicit list. There is no query string (cs-uri-query), no
# cookie and no request header beyond Referer and User-Agent: the summary needs
# the page, the status, the referrer, the user agent (bots, unique visitors),
# the address (unique visitors, hashed in memory and never stored) and the
# country CloudFront derives itself (c-country, so no IP database is needed).

locals {
  # Built from the name, not read from the resource, so the bucket policy can
  # name exactly this source without a cycle through the delivery.
  delivery_source_name = "${var.name_prefix}-site-access"
  delivery_source_arn  = "arn:aws:logs:us-east-1:${data.aws_caller_identity.current.account_id}:delivery-source:${local.delivery_source_name}"

  log_fields = [
    "date",
    "time",
    "c-ip",
    "cs-method",
    "cs-uri-stem",
    "sc-status",
    "cs(Referer)",
    "cs(User-Agent)",
    "c-country",
    "sc-content-type",
  ]
}

resource "aws_cloudwatch_log_delivery_source" "site" {
  provider = aws.us_east_1

  name         = local.delivery_source_name
  log_type     = "ACCESS_LOGS"
  resource_arn = var.distribution_arn
  tags         = var.tags
}

resource "aws_cloudwatch_log_delivery_destination" "site" {
  provider = aws.us_east_1

  name          = "${var.name_prefix}-site-access-s3"
  output_format = "w3c"
  tags          = var.tags

  delivery_destination_configuration {
    destination_resource_arn = "${aws_s3_bucket.logs.arn}/${trimsuffix(var.log_prefix, "/")}"
  }
}

# Keys: <prefix><DistributionId>/<yyyy>/<MM>/<dd>/<file>.gz, the layout the
# sitestats function reads (internal/sitestats): a day's files are the keys
# under the prefix that contain the segment yyyy/MM/dd/.
resource "aws_cloudwatch_log_delivery" "site" {
  provider = aws.us_east_1

  delivery_source_name     = aws_cloudwatch_log_delivery_source.site.name
  delivery_destination_arn = aws_cloudwatch_log_delivery_destination.site.arn
  record_fields            = local.log_fields
  tags                     = var.tags

  s3_delivery_configuration {
    suffix_path                 = "{DistributionId}/{yyyy}/{MM}/{dd}"
    enable_hive_compatible_path = false
  }

  # The delivery is validated against the bucket policy when it is created.
  depends_on = [aws_s3_bucket_policy.logs, aws_s3_bucket_lifecycle_configuration.logs]
}
