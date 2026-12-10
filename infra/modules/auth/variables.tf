# variables.tf — every input this module reads (T019-T021, and the prod
# custom domain decision). No wrong value here fails silently: env,
# custom_domain_name, the two parameter-path overrides, public_hostname
# and the two URL paths all carry a validation block
# (infra/modules/README.md's convention; see infra/envs/dev/variables.tf
# for the pattern this follows).

variable "name_prefix" {
  type        = string
  description = "Resource name prefix for this environment, no trailing separator (\"tl-dev\" or \"tl-prod\"). Every resource in this module composes its name from this plus \"-\"."
}

variable "tags" {
  type        = map(string)
  description = "Tags carrying at minimum the environment and the mission that created it, applied to every taggable resource."
  default     = {}
}

variable "env" {
  type        = string
  description = "Deployment environment name, used to compose the default /techlatam/<env>/google/... parameter paths (data-model.md's Stored parameter table)."

  validation {
    condition     = contains(["dev", "prod"], var.env)
    error_message = "env must be \"dev\" or \"prod\"."
  }
}

variable "region" {
  type        = string
  description = "AWS region this pool is created in. Composes the hosted_domain output (<domain>.auth.<region>.amazoncognito.com) when var.custom_domain_name is null (the prefix-domain shape) — the pool domain resource exposes no attribute with the full hostname for a prefix domain. Unused when var.custom_domain_name is set (domain.tf), since a custom domain's full hostname is the input itself."
}

variable "public_hostname" {
  type        = string
  description = "The environment's single public hostname (research R5: \"techlatam.dev\" for prod, \"dev.techlatam.dev\" for dev), with no scheme and no trailing slash. Composes callback_urls and logout_urls — never a literal domain (C-005)."

  validation {
    condition     = !startswith(var.public_hostname, "http") && !endswith(var.public_hostname, "/")
    error_message = "public_hostname must be a bare hostname (no scheme, no trailing slash) — this module adds \"https://\" itself."
  }
}

variable "custom_domain_name" {
  type        = string
  description = "The pool's full custom sign-in hostname, e.g. \"auth.techlatam.dev\" (ARCHITECTURE §20, line 298). Set only in prod; null in dev, which keeps the default Cognito prefix domain (research R5, superseded 2026-11-30). One module serves both shapes from this single input (domain.tf) — never a literal domain here (C-005), and never a per-environment duplicate of this module's resources."
  default     = null

  validation {
    condition     = var.custom_domain_name == null || can(regex("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$", var.custom_domain_name))
    error_message = "custom_domain_name must be null or a valid DNS hostname (e.g. auth.example.com)."
  }
}

variable "callback_path" {
  type        = string
  description = "Path appended to public_hostname for the app client's OAuth callback URL. Must start with \"/\"; the website's actual route is WP09's to confirm."
  default     = "/auth/callback"

  validation {
    condition     = startswith(var.callback_path, "/")
    error_message = "callback_path must start with \"/\"."
  }
}

variable "logout_path" {
  type        = string
  description = "Path appended to public_hostname for the app client's logout redirect URL. Must start with \"/\"."
  default     = "/"

  validation {
    condition     = startswith(var.logout_path, "/")
    error_message = "logout_path must start with \"/\"."
  }
}

variable "logout_locales" {
  type        = list(string)
  description = "The site's locales (web/src/i18n/locales.ts). Each one gets its session_end_paths registered as logout URLs on the app client."
  default     = ["en", "es", "pt"]

  validation {
    condition     = alltrue([for l in var.logout_locales : can(regex("^[a-z]+$", l))])
    error_message = "logout_locales must be lowercase letters only, with no slash."
  }
}

variable "session_end_paths" {
  type        = list(string)
  description = "The pages (under /<locale>/) that Cognito's /logout may return to: where a banned account, a deleted account and a refused session land once the hosted session has ended (v0-38). Must match the web's static pages."
  default     = ["account-suspended", "account-deleted", "sign-in"]

  validation {
    condition     = alltrue([for p in var.session_end_paths : can(regex("^[a-z][a-z-]*$", p))])
    error_message = "session_end_paths must be lowercase words with hyphens and no slash."
  }
}

variable "google_client_id_parameter_name" {
  type        = string
  description = "Overrides the default /techlatam/<env>/google/client-id SSM parameter path (String). Usually left null."
  default     = null

  validation {
    condition     = var.google_client_id_parameter_name == null || startswith(var.google_client_id_parameter_name, "/techlatam/")
    error_message = "google_client_id_parameter_name must start with \"/techlatam/\" when set."
  }
}

variable "google_client_secret_parameter_name" {
  type        = string
  description = "Overrides the default /techlatam/<env>/google/client-secret SSM parameter path (SecureString). Usually left null. This module reads the parameter's value only to configure the identity provider (C-006); it never re-exposes it."
  default     = null

  validation {
    condition     = var.google_client_secret_parameter_name == null || startswith(var.google_client_secret_parameter_name, "/techlatam/")
    error_message = "google_client_secret_parameter_name must start with \"/techlatam/\" when set."
  }
}

variable "google_authorize_scopes" {
  type        = string
  description = "Space-separated OAuth scopes requested from Google (ARCHITECTURE §20.3)."
  default     = "openid email profile"
}

variable "password_minimum_length" {
  type        = number
  description = "Minimum password length for the user pool's native password policy."
  default     = 12

  validation {
    condition     = var.password_minimum_length >= 8
    error_message = "password_minimum_length must be at least 8 (Cognito's own floor)."
  }
}

variable "access_token_validity_minutes" {
  type        = number
  description = "Access token validity, in minutes."
  default     = 60
}

variable "id_token_validity_minutes" {
  type        = number
  description = "ID token validity, in minutes."
  default     = 60
}

variable "refresh_token_validity_days" {
  type        = number
  description = "Refresh token validity, in days."
  default     = 30
}

variable "parent_domain_ready" {
  type        = string
  description = "Any value that exists only once the parent domain's A record does, e.g. the site module's apex record fqdn. Cognito refuses to create a custom domain until that record resolves, and this module cannot see another module's records, so the environment root passes it here: the pool domain then waits for the record (a reference in its precondition is an ordering edge) and its precondition fails the plan when a custom domain is set without it. Set in both roots (same argument, for parity); harmless in dev, which has no custom domain. Used for ordering only; its value is not read."
  default     = null
}
