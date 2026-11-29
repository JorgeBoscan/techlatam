# AGENTS.md — infrastructure (`infra/`)

Rules for Terraform. They add to the root [AGENTS.md](../AGENTS.md), which still applies.

## Commands
| Command | What it does |
|---|---|
| `terraform fmt -check -recursive` | Formatting check |
| `terraform validate` | Validates each environment |
| `tflint --recursive` | Lint (`.tflint.hcl`) |
| `checkov -d .` (or `tfsec`) | Security checks |

## Rules
- **Never run `terraform apply`** unless the maintainer asks in that session; propose a `terraform plan` instead.
- **No paid resource without the maintainer's approval**, with its expected monthly cost. No NAT Gateway, load balancer, RDS or always-on compute (ARCHITECTURE §1).
- **Nothing private in this folder:** no account IDs, emails, domain IDs or secrets; real values live in `prod.tfvars` in the private data repo or in GitHub environment variables; `example.tfvars` has fake values only.
- **Modules in `modules/`, environments in `envs/dev` and `envs/prod`;** every resource name carries the environment prefix (`tl-dev-*`, `tl-prod-*`).
- **Every variable and output has a description and a type.**
- **Pin provider versions** (`hashicorp/aws`, `neondatabase/neon`); upgrades come from Dependabot PRs only.
- **Least privilege:** one IAM role per Lambda; the narrow country-pages role can only write its S3 prefixes and create CloudFront invalidations (ARCHITECTURE §12.2).
