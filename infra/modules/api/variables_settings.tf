# variables_settings.tf — inputs for the admin settings refresh (v0-09, FR-019,
# C-008): which private data repo and ref the API reads, and the name of the
# one SSM parameter holding the read-only GitHub token (created by hand, see
# settings.tf). Kept apart from variables.tf, which the site work also changes.

variable "settings_repo" {
  type        = string
  description = "The private data repo the API's settings refresh reads, as owner/name. No default: the real value comes from the environment's tfvars or the GitHub environment variables, never from the data repo itself (FR-019)."
  validation {
    condition     = can(regex("^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$", var.settings_repo))
    error_message = "settings_repo must be owner/name, with letters, digits, dots, dashes or underscores only."
  }
}

variable "settings_ref" {
  type        = string
  description = "The branch or tag of settings_repo the refresh reads."
  default     = "main"
  validation {
    condition     = length(var.settings_ref) > 0
    error_message = "settings_ref must not be empty."
  }
}

variable "settings_token_parameter_name" {
  type        = string
  description = "Name of the SecureString parameter that holds the GitHub token, for example /techlatam/<env>/settings/github_token. Terraform does not create it: the maintainer creates it by hand, under this name, before applying. Terraform only builds its ARN for the api role."
  validation {
    condition     = startswith(var.settings_token_parameter_name, "/")
    error_message = "settings_token_parameter_name must start with a slash, like the other parameters' names."
  }
}
