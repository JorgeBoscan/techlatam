# sns-subscriber.tf — planted positive control for
# check-no-forbidden-types.sh's SNS_SUBSCRIBER rule (kitty-specs WP11
# T049; C-008's "notification only" boundary). Two shapes, one per
# sub-match this rule claims to detect:
#   - a subscription protocol that is not "email"
#   - an endpoint written as a Lambda/SQS ARN (the colon-vs-underscore
#     gap infra/modules/cost/README.md:146-164 documents: the pattern
#     `aws_lambda` never matches `arn:aws:lambda:...`, colon not
#     underscore)
terraform {
  required_version = "~> 1.17.2"
}

resource "aws_sns_topic_subscription" "fixture_protocol" {
  topic_arn = "arn:aws:sns:us-east-2:123456789012:fixture"
  protocol  = "lambda"
  endpoint  = "arn:aws:lambda:us-east-2:123456789012:function:fixture"
}

resource "aws_sns_topic_subscription" "fixture_sqs_endpoint" {
  topic_arn = "arn:aws:sns:us-east-2:123456789012:fixture"
  protocol  = "sqs"
  endpoint  = "arn:aws:sqs:us-east-2:123456789012:fixture"
}
