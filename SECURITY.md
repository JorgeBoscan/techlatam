# Security policy

## Reporting a vulnerability

Please **don't open a public issue** for security problems.

- Use GitHub's private vulnerability reporting (**Security → Report a vulnerability**) on this repository, or
- email **security@techlatam.dev**.

Include what you found, how to reproduce it, and what an attacker could do with it. You'll get an answer within 5 business days. This is a one-person, unpaid project: there's no bug bounty, but valid reports are credited in the release notes if you want.

## Scope

In scope:
- `techlatam.dev`, its API and the MCP server;
- the code in this repository.

Out of scope:
- denial of service and load testing (rate limits and a cost cut-off are intentional; please don't test them against production);
- the third-party job sources and their sites;
- social engineering, physical attacks, spam;
- reports from automated scanners without a demonstrated impact.

## Safe harbor

Good-faith research that respects this policy won't be pursued. Please:
- use only your own account and test data; never access, change or delete other users' data;
- stop and report as soon as you reach data that isn't yours;
- give us reasonable time to fix the issue before disclosing it.

## Supported versions

Only the version currently deployed at `techlatam.dev` (the `main` branch) gets fixes.
