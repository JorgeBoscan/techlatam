# dev_gate.tf — the browser credential for dev's website (v0-39). Dev only:
# prod's site gets no gate (modules_site.tf passes null there). The
# password lives only in Terraform state (private, encrypted S3 backend);
# the site module puts nothing but its SHA-256 into the CloudFront
# Function. 32 letters and digits, so it types cleanly into a prompt.
#
# Rotate (maintainer only): terraform apply -replace=random_password.site_basic_auth

locals {
  site_basic_auth_username = "techlatam"
}

resource "random_password" "site_basic_auth" {
  length  = 32
  special = false
}

output "site_basic_auth_username" {
  description = "Username for dev's website password prompt (not a secret)."
  value       = local.site_basic_auth_username
}

output "site_basic_auth_password" {
  description = "Password for dev's website prompt. Sensitive: read it with `terraform -chdir=infra/envs/dev output -raw site_basic_auth_password`."
  value       = random_password.site_basic_auth.result
  sensitive   = true
}
