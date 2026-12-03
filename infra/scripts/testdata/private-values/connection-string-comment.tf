# connection-string-comment.tf — planted positive control for
# check-no-private-values.sh's CONN_STRING rule when the value sits
# inside a `#` comment (kitty-specs WP11, review cycle 1 finding): the
# comment-blanking in scannable() only ever applies to DOMAIN/EMAIL, so
# CONN_STRING (and ACCOUNT_ID/NEON_ID) must still catch this shape.
# Structurally valid, semantically impossible (spec C-005): an .invalid
# host and an obviously-fake password — never resolved by adding a
# `gitleaks` ignore (gitleaks does not flag this comment form either,
# which is exactly the "no gate anywhere" hole this fixture proves is
# now closed by THIS script).
#
# postgresql://fixtureuser:not-a-real-password-2@fixture-ep.example.invalid:5432/techlatam
terraform {
  required_version = "~> 1.17.2"
}
