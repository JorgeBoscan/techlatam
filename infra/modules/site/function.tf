# function.tf — the one viewer-request CloudFront Function on the site
# distribution, split out of cloudfront.tf once adding the dev gate would
# have taken that file past NFR-008's 200-line ceiling (infra/modules/
# README.md's Size section). The resource address is unchanged.

# --- Trailing slash (WP14, FR-007) and the dev gate (v0-39) -----------------
#
# Pages are stored under short keys (en/faq), so /en/faq/ names no object.
# This viewer-request function drops one trailing slash. CloudFront allows
# one viewer-request function per behaviour, so the dev gate (var.basic_auth)
# is composed with that code instead of added beside it: robots.txt first,
# then the Basic check, then the same slash rule (functions/dev-gate.js.tftpl
# includes trailing-slash.js with its handler renamed, so the rule is not
# copied). With the gate off, code and comment are exactly the original, so
# prod's plan does not change. Only the SHA-256 of the expected header value
# reaches the code, never the password. CloudFront Functions are free at this
# volume (no paid resource).
locals {
  # Whether the gate is on is not secret; the bool is derived from a
  # sensitive variable, so it is unwrapped here.
  dev_gate = nonsensitive(var.basic_auth != null)

  trailing_slash_source = file("${path.module}/functions/trailing-slash.js")

  # nonsensitive() only around the hash: it is one-way, and the password
  # itself never enters the function code.
  dev_gate_code = local.dev_gate ? templatefile("${path.module}/functions/dev-gate.js.tftpl", {
    expected_sha256       = nonsensitive(sha256(join("", ["Basic ", base64encode(join(":", [var.basic_auth.username, var.basic_auth.password]))])))
    trailing_slash_source = replace(local.trailing_slash_source, "function handler(event)", "function trailingSlash(event)")
  }) : null
}

resource "aws_cloudfront_function" "trailing_slash" {
  provider = aws.us_east_1

  name    = "${var.name_prefix}-trailing-slash"
  comment = local.dev_gate ? "Dev gate: Basic auth, robots.txt, then drop one trailing slash" : "Drop one trailing slash so /en/faq/ finds the object en/faq"
  runtime = "cloudfront-js-2.0"
  publish = true
  code    = local.dev_gate ? local.dev_gate_code : local.trailing_slash_source
}
