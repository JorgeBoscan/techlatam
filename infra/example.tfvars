# example.tfvars — fake values only. Copy to a gitignored *.tfvars and fill
# in real values, or pass them as GitHub environment variables / a tfvars
# file from the private data repository. Never commit real values here
# (infra/AGENTS.md).

environment     = "dev"
aws_region      = "us-east-2"
domain_name     = "example.invalid"
alert_email     = "alerts@example.com"
neon_project_id = "example-project-00000000"
