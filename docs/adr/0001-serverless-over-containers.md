# 0001. Serverless over containers

Status: Accepted. Decided 2026-11-27 and 2026-11-30 (DECISIONS rows of those dates); recorded 2026-12-22 (written after the decision, see [README](README.md)).

## Context

The service must cost at most US$10 a month, with about US$2–6 expected ([PRD §4](../PRD.md), [ARCHITECTURE §20.7](../ARCHITECTURE.md)). The load is a daily ingestion run plus light API and MCP traffic. An idle service should cost nothing.

AWS is built last, behind interfaces, so local work costs US$0 (DECISIONS 2026-11-27).

## Options

- **Lambda, zip artifact, `provided.al2023`, AWS Lambda Web Adapter layer.** The API and MCP binaries run unmodified. Chosen (DECISIONS 2026-11-30; v0-07 research R4).
- **Lambda with a custom `bootstrap` and the `aws-lambda-go` proxy.** Rejected for the API and MCP: it needs a Lambda-specific `main` in `cmd/` (v0-07 research R4). The ingestion function does use `aws-lambda-go` (DECISIONS 2026-12-05).
- **Lambda container images.** Rejected: registry storage cost, larger cold starts, and a push step in every deploy (v0-07 research R4).
- **Always-on compute (ECS, EC2, EKS, App Runner), a VPC, NAT Gateway, load balancer or RDS.** Excluded: [ARCHITECTURE §1](../ARCHITECTURE.md) says "No VPC, NAT Gateway, load balancer, RDS or always-on compute", and v0-07 `spec.md` FR-004 and C-004 repeat it.
- **API Gateway REST API.** Rejected for the HTTP API: about US$1.00 against about US$3.50 per million requests (v0-07 research R3).

## Decision

Run the whole backend on Lambda behind an API Gateway HTTP API, with EventBridge starting ingestion. The code is a normal `net/http` server (DECISIONS 2026-11-29), so a thin adapter is all Lambda needs.

One Terraform definition declares the whole shape (DECISIONS 2026-11-30, v0-07).

## Consequences

- The same binary can move to Fargate or a VM without a rewrite, and runs locally as a long-running server ([ARCHITECTURE §1](../ARCHITECTURE.md), "Service shape").
- Nothing stays running between requests: no in-memory state, Neon's pooler, short MCP calls, long work as scheduled jobs ([ARCHITECTURE §1](../ARCHITECTURE.md)).
- Migrations are backward compatible, so deploys have no downtime (DECISIONS 2026-11-28).
- A request after idle time can start a new Lambda instance. [SLO.md](../SLO.md) (SLO 2) describes how a cold start shows in a trace.
- The adapter sits in every request path and is pinned by version (v0-07 research R4, "Open consequence").
- Forbidden resource types are caught by `infra/scripts/check-no-forbidden-types.sh`, which has planted fixtures under `infra/scripts/testdata/forbidden-types/`.

## Sources

- DECISIONS 2026-11-27, 2026-11-28, 2026-11-29, 2026-11-30, 2026-12-05.
- [ARCHITECTURE §1, §20.7](../ARCHITECTURE.md); [PRD §4](../PRD.md).
- `kitty-specs/v0-07-aws-deployment-01M8P657/research.md` R3, R4; its `spec.md` FR-004, C-004.
- `infra/scripts/check-no-forbidden-types.sh`.
