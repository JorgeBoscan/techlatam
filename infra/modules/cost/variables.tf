# variables.tf — inputs for the two spend budgets and the one
# notification topic (cost module). Every amount and every address below
# is an input, never a literal in main.tf (root AGENTS.md: "no hardcoded
# behaviour that belongs in configuration"; C-005). WP09 supplies the real
# per-environment values; this folder only ever sees `example.invalid`
# (C-005).

variable "name_prefix" {
  type        = string
  description = "Resource name prefix for this environment, no trailing separator (\"tl-dev\" or \"tl-prod\"). Every resource composes its name from this plus \"-\", so dev's and prod's budgets and topic are distinguishable in one account-wide console (spec C-003)."
}

variable "tags" {
  type        = map(string)
  description = "Tags carrying at minimum the environment and the mission that created it, applied to every resource this module declares: the topic and each of the two budgets (aws_budgets_budget does accept a tags argument in the pinned provider version, 6.74.0)."
  default     = {}
}

variable "budget_thresholds" {
  type        = list(number)
  description = "The two monthly spend thresholds in USD, ascending (ARCHITECTURE §16/§20.4: US$5 \"look at this\", US$10 the charter's hard ceiling). One budget is declared per entry via for_each. Never a third entry: this keeps every environment call at the two amounts ARCHITECTURE names, and keeps README.md's free-allowance arithmetic — which is an open question pending confirmation against AWS's pricing page (NFR-005) — from gaining a third variable while unresolved."

  validation {
    condition     = length(var.budget_thresholds) == 2
    error_message = "budget_thresholds must have exactly two entries — ARCHITECTURE §16/§20.4 names exactly two amounts (US$5 warning, US$10 ceiling), and a third would also change README.md's free-allowance arithmetic (NFR-005), which is an open question pending confirmation against AWS's pricing page."
  }

  validation {
    condition     = alltrue([for t in var.budget_thresholds : t > 0])
    error_message = "every entry in budget_thresholds must be a positive amount."
  }

  validation {
    condition     = length(var.budget_thresholds) < 2 || var.budget_thresholds[0] < var.budget_thresholds[1]
    error_message = "budget_thresholds must be strictly ascending (e.g. [5, 10]) — the first entry is the early warning, the second is the hard ceiling."
  }
}

variable "alert_email" {
  type        = string
  description = "Mailbox that receives the one email subscription on the alerts topic (the maintainer's address). Supplied by the environment root at creation time; this module never sees a real address (C-005) — fixtures use alerts@example.invalid."

  validation {
    condition     = can(regex("^[^@\\s]+@[^@\\s]+\\.[^@\\s]+$", var.alert_email))
    error_message = "alert_email must look like an email address (local@domain.tld)."
  }
}
