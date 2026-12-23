# infra/modules/sitelogs

The public site's visit counts (v1-24, F15 part 1), with nothing stored that
identifies a visitor. Gate 1 (maintainer, 2026-12-16): one log bucket per
environment plus one daily Lambda, under US$1 a month each, raw logs kept 3 days.

- **Log bucket** (`main.tf`): private (all four public-access settings on),
  SSE-S3, ACLs off (`BucketOwnerEnforced`), versioning off (throw-away logs; a
  dated checkov reason is recorded), a lifecycle rule expiring every object after
  `log_expiry_days` (1 to 7) and aborting incomplete uploads after 1 day. The
  bucket policy lets only `delivery.logs.amazonaws.com` `s3:PutObject`, only under
  the log prefix, only for this account and this environment's one delivery source.
- **CloudFront standard logging v2** (`delivery.tf`, `aws.us_east_1` alias): a
  delivery source on the site distribution, an S3 destination in w3c format and the
  delivery, with an explicit field list (`date`, `time`, `c-ip`, `cs-method`,
  `cs-uri-stem`, `sc-status`, `cs(Referer)`, `cs(User-Agent)`, `c-country`,
  `sc-content-type`). Never the query string, never cookies. Keys are
  `<log_prefix><DistributionId>/yyyy/MM/dd/<file>.gz`, the layout `internal/sitestats`
  reads.
- **sitestats function** (`function.tf`): arm64 `provided.al2023`, a daily
  EventBridge rule, its own role (S3 read-only on the log prefix of this bucket, its
  own log group, the pooled database parameter), an Errors alarm on the cost
  module's alerts topic. It is told the bucket, prefix, site host and the expiry
  (`SITE_LOGS_EXPIRY_DAYS`) from the same variables the bucket uses; the module
  test fails if the function's number and the lifecycle's differ.
  With `budget_name` set (the cost module's budget) the role also gets one
  `ReadOwnBudget` statement, `budgets:ViewBudget` on that one budget's ARN, and the
  function gets `AWS_BUDGET_NAME` and `AWS_ACCOUNT_ID`: the daily run records the
  month-to-date AWS spend (v1-55, AGENTS.md outbound exception 4). Empty leaves
  both out and no AWS row is recorded.

## Before the first apply (the maintainer applies; this module is never applied by an agent)

- The delivery source and destination are created in us-east-1 (CloudFront is
  global) and the bucket in the default region. Whether the account's SCP lets a
  v1 delivery from us-east-1 write to that bucket is only known at the dev apply
  (research R1). If it refuses, the fallback is a bucket in us-east-1 if the SCP
  allows S3 there; otherwise stop and ask.
- The sitestats function has no reserved concurrency (a daily run, no public
  invocation path, re-running a day replaces its totals).
- `infra/modules/site` keeps its `CKV_AWS_86` skip: that check looks at the
  distribution's legacy `logging_config`, which this module deliberately does not use.
