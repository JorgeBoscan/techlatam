# 0002. Neon over RDS

Status: Accepted. Decided 2026-11-27 (DECISIONS row of that date; dev and prod branches 2026-11-28; adopted by `import` 2026-11-30); recorded 2026-12-22 (written after the decision, see [README](README.md)).

## Context

The service needs PostgreSQL. It must stay inside a US$10 monthly ceiling and use no always-on compute ([ARCHITECTURE §1](../ARCHITECTURE.md)). The expected total is about US$2–6, and Neon is counted at $0 in it ([ARCHITECTURE §20.7](../ARCHITECTURE.md)).

## Options

- **Neon, free plan.** Postgres that scales to zero ([ARCHITECTURE §2](../ARCHITECTURE.md)). Chosen.
- **RDS.** Rejected for cost, in the log's own words: "RDS would cost ~US$12–15/month on its own" (DECISIONS 2026-11-27). That alone is above the whole ceiling. [ARCHITECTURE §1](../ARCHITECTURE.md) also lists RDS among the things the design does not use.

## Decision

Use Neon on the free plan: "Neon (Postgres, free plan) instead of RDS" (DECISIONS 2026-11-27).

- `dev` and `prod` are two Neon branches of one project, not two projects (DECISIONS 2026-11-28).
- Terraform adopts the existing project and its two branches by `import` only. It never creates the databases or the application role (DECISIONS 2026-11-30).
- Postgres is version 18.7 locally and in CI; 18 is Neon's default for new projects (DECISIONS 2026-11-29, which supersedes the same day's Postgres 17 row).
- Migrations run over a direct, unpooled connection string. The runtime uses the pooled endpoint (DECISIONS 2026-11-30; [ARCHITECTURE §1](../ARCHITECTURE.md), "Service shape").

## Consequences

- The database costs $0 ([ARCHITECTURE §20.7](../ARCHITECTURE.md)).
- Restores go back at most 6 hours, the Neon Free plan's maximum, and there is no other backup. Restores are not tested yet ([PRD F16](../PRD.md); DECISIONS 2026-12-16).
- The free plan stops at its limits ([ARCHITECTURE §16](../ARCHITECTURE.md), "Paid resources"). If the Neon plan changes, the privacy policy and PRD F16 must change with it (DECISIONS 2026-12-16).
- The schema must still run on RDS, so the choice can be reversed ([ARCHITECTURE §2](../ARCHITECTURE.md)).
- The Terraform check `infra/scripts/check-no-forbidden-types.sh` fails on `aws_db_instance` and `aws_rds_cluster`, so RDS cannot be added by accident.

## Sources

- DECISIONS 2026-11-27, 2026-11-28, 2026-11-29, 2026-11-30, 2026-12-16.
- [ARCHITECTURE §1, §2, §16, §20.7](../ARCHITECTURE.md); [PRD F16](../PRD.md).
- `infra/scripts/check-no-forbidden-types.sh`.
