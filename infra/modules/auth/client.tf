# client.tf — the app client whose URLs match the environment's one
# public hostname (T021 steps 2-3). The hosted sign-in domain and its
# certificate (dev prefix domain vs. prod custom domain, research R5
# superseded 2026-11-30) live in domain.tf — split out once this file's
# domain decision grew its own certificate, validation and ordering
# concerns (infra/modules/README.md's Size section).

# --- App client (T021 steps 2-3) --------------------------------------------
resource "aws_cognito_user_pool_client" "web" {
  name         = "${var.name_prefix}-web"
  user_pool_id = aws_cognito_user_pool.this.id

  # No client secret: the website is a public client (browser-side,
  # authorization-code flow with PKCE). A secret baked into a browser
  # app is a secret that cannot actually be kept — so this stays false
  # explicitly rather than merely defaulting to it.
  generate_secret = false

  allowed_oauth_flows                  = ["code"]
  allowed_oauth_flows_user_pool_client = true
  allowed_oauth_scopes                 = ["openid", "email", "profile"]

  # Google only: PRD §12.1 names Google sign-in, not a separate Cognito
  # username/password flow, so "COGNITO" is deliberately absent here.
  # Referencing the identity provider's own provider_name attribute
  # (idp.tf), not the literal string "Google", means a failed Google
  # provider (idp.tf's missing-parameter read or empty-secret
  # precondition) also blocks this client from ever being created.
  supported_identity_providers = [aws_cognito_identity_provider.google.provider_name]

  # Built from public_hostname, never a literal domain (C-005).
  callback_urls = ["https://${var.public_hostname}${var.callback_path}"]
  logout_urls   = ["https://${var.public_hostname}${var.logout_path}"]

  # Explicit, not a provider default (same reasoning as the password
  # policy in main.tf): each is a security-relevant setting with a
  # described input and default, visible here rather than implied.
  access_token_validity  = var.access_token_validity_minutes
  id_token_validity      = var.id_token_validity_minutes
  refresh_token_validity = var.refresh_token_validity_days

  token_validity_units {
    access_token  = "minutes"
    id_token      = "minutes"
    refresh_token = "days"
  }
}
